package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const AppDirName = "ScnuJw"

// Paths holds resolved per-user application directories.
type Paths struct {
	UserData  string // %AppData%\ScnuJw
	Cache     string // %LocalAppData%\ScnuJw\cache
	Downloads string // %LocalAppData%\ScnuJw\downloads
	Logs      string // %LocalAppData%\ScnuJw\logs
	Backups   string // %AppData%\ScnuJw\backups
}

// ResolvePaths computes standard Windows (or fallback XDG/OS) application directories.
func ResolvePaths() (Paths, error) {
	roamingRoot := strings.TrimSpace(os.Getenv("APPDATA"))
	if roamingRoot == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return Paths{}, fmt.Errorf("platform: resolve roaming appdata: %w", err)
		}
		roamingRoot = dir
	}

	localRoot := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if localRoot == "" {
		dir, err := os.UserCacheDir()
		if err != nil {
			localRoot = roamingRoot
		} else {
			localRoot = dir
		}
	}

	return ResolvePathsWithRoot(roamingRoot, localRoot), nil
}

// ResolvePathsWithRoot constructs Paths under injected roaming and local roots (for tests).
func ResolvePathsWithRoot(roamingRoot, localRoot string) Paths {
	userData := filepath.Join(roamingRoot, AppDirName)
	localBase := filepath.Join(localRoot, AppDirName)
	return Paths{
		UserData:  userData,
		Cache:     filepath.Join(localBase, "cache"),
		Downloads: filepath.Join(localBase, "downloads"),
		Logs:      filepath.Join(localBase, "logs"),
		Backups:   filepath.Join(userData, "backups"),
	}
}

// Ensure creates all application directories if they do not already exist.
func (p Paths) Ensure() error {
	dirs := []string{
		p.UserData,
		p.Cache,
		p.Downloads,
		p.Logs,
		p.Backups,
	}
	for _, dir := range dirs {
		if strings.TrimSpace(dir) == "" {
			continue
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("platform: mkdir %q: %w", dir, err)
		}
	}
	return nil
}

// ResolveAndEnsure resolves application paths and creates all required directories.
func ResolveAndEnsure() (Paths, error) {
	p, err := ResolvePaths()
	if err != nil {
		return Paths{}, err
	}
	if err := p.Ensure(); err != nil {
		return Paths{}, err
	}
	return p, nil
}

func (p Paths) DBPath() string {
	return filepath.Join(p.UserData, "scnujw.db")
}

func (p Paths) VaultKeyPath() string {
	return filepath.Join(p.UserData, "vault.key")
}

func (p Paths) VaultBinPath() string {
	return filepath.Join(p.UserData, "vault.bin")
}

func (p Paths) AgentBackupDir(agent string) string {
	return filepath.Join(p.Backups, "agents", agent)
}
