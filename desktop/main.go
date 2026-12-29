package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/azurenigmas/scnujw/desktop/internal/app"
	"github.com/azurenigmas/scnujw/desktop/internal/core/store"
	"github.com/azurenigmas/scnujw/desktop/internal/platform"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin/moodlemcp"
	"github.com/azurenigmas/scnujw/desktop/internal/vault"
)

func main() {
	// CRITICAL: Dispatch headless MCP stdio/HTTP mode BEFORE touching any MyGo GUI API
	// or acquiring the single-instance lock. Stdout MUST stay strictly JSON-RPC clean.
	if len(os.Args) >= 2 && os.Args[1] == "mcp" {
		if err := runMCP(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "scnujw mcp: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := app.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "scnujw: %v\n", err)
		os.Exit(1)
	}
}

func runMCP(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Allow optional subcommand `mcp moodle [flags...]`.
	if len(args) > 0 && args[0] == "moodle" {
		args = args[1:]
	}

	paths, err := platform.ResolveAndEnsure()
	if err != nil {
		return err
	}
	v, err := vault.Open(paths.UserData)
	if err != nil {
		return err
	}
	st, err := store.Open(ctx, paths.DBPath())
	if err != nil {
		return err
	}
	defer st.Close()

	stderrLogger := slog.New(moodlemcp.WrapRedactedHandler(
		slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}),
	))
	host := app.NewHost(app.HostOptions{
		Vault:  v,
		KV:     st,
		Paths:  paths,
		Logger: stderrLogger,
	})
	return moodlemcp.RunCLI(ctx, host, args)
}
