package app

import (
	"log/slog"

	"github.com/azurenigmas/scnujw/desktop/internal/platform"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin/moodlemcp"
)

// Host bridges ScnuJw host resources (Vault, KV/audit store, Paths, notifications,
// redacted logger, UI event emitter) to plugins and headless MCP CLI invocations.
type Host struct {
	vault    plugin.Vault
	kv       plugin.KVStore
	paths    plugin.Paths
	log      *slog.Logger
	onNotify func(plugin.NotifyRequest)
	onToast  func(string)
	onEmit   func(plugin.Event)
}

var _ plugin.Host = (*Host)(nil)

// HostOptions configures a Host instance.
type HostOptions struct {
	Vault    plugin.Vault
	KV       plugin.KVStore
	Paths    platform.Paths
	Logger   *slog.Logger
	OnNotify func(plugin.NotifyRequest)
	OnToast  func(string)
	OnEmit   func(plugin.Event)
}

// NewHost constructs a plugin.Host implementation with redacted logging.
func NewHost(opts HostOptions) *Host {
	var logger *slog.Logger
	if opts.Logger != nil {
		logger = slog.New(moodlemcp.WrapRedactedHandler(opts.Logger.Handler()))
	} else {
		logger = slog.New(moodlemcp.WrapRedactedHandler(slog.Default().Handler()))
	}
	return &Host{
		vault: opts.Vault,
		kv:    opts.KV,
		paths: plugin.Paths{
			UserData:  opts.Paths.UserData,
			Cache:     opts.Paths.Cache,
			Downloads: opts.Paths.Downloads,
			Logs:      opts.Paths.Logs,
			Backups:   opts.Paths.Backups,
		},
		log:      logger,
		onNotify: opts.OnNotify,
		onToast:  opts.OnToast,
		onEmit:   opts.OnEmit,
	}
}

func (h *Host) Vault() plugin.Vault { return h.vault }
func (h *Host) KV() plugin.KVStore  { return h.kv }
func (h *Host) Paths() plugin.Paths { return h.paths }
func (h *Host) Log() *slog.Logger   { return h.log }

func (h *Host) Notify(req plugin.NotifyRequest) {
	if h.onNotify != nil {
		h.onNotify(req)
	}
}

func (h *Host) Toast(message string) {
	if h.onToast != nil {
		h.onToast(message)
	}
}

func (h *Host) Emit(ev plugin.Event) {
	if h.onEmit != nil {
		h.onEmit(ev)
	}
}
