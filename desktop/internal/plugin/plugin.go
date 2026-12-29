package plugin

import (
	"context"
	"log/slog"
	"time"
)

type Capability string

const (
	CapMCP        Capability = "mcp"
	CapTools      Capability = "tools"
	CapVault      Capability = "vault"
	CapNotify     Capability = "notify"
	CapBackground Capability = "background"
)

type Meta struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Version      string       `json:"version"`
	Icon         string       `json:"icon"`
	Summary      string       `json:"summary"`
	Builtin      bool         `json:"builtin"`
	Capabilities []Capability `json:"capabilities"`
}

type State int

const (
	Stopped State = iota
	Starting
	Ready
	NeedsAuth
	NeedsConfirm
	Error
)

func (s State) String() string {
	switch s {
	case Stopped:
		return "已停用"
	case Starting:
		return "启动中"
	case Ready:
		return "已就绪"
	case NeedsAuth:
		return "需认证"
	case NeedsConfirm:
		return "待确认"
	case Error:
		return "异常"
	default:
		return "未知"
	}
}

type Status struct {
	State   State          `json:"state"`
	Detail  string         `json:"detail"`
	Since   time.Time      `json:"since"`
	LastErr string         `json:"last_err,omitempty"`
	Stats   map[string]int `json:"stats,omitempty"`
}

type Tool struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Tier        int    `json:"tier"` // 0=read, 1=low-risk write, 2=confirm-gated write
	Available   bool   `json:"available"`
	Source      string `json:"source"` // "wstoken" | "sso" | "unavailable"
	InputSchema any    `json:"input_schema"`
}

type Field struct {
	Key            string   `json:"key"`
	Kind           string   `json:"kind"` // switch | segmented | number | path | checkbox-list | text
	Label          string   `json:"label"`
	Help           string   `json:"help,omitempty"`
	Options        []string `json:"options,omitempty"`
	Default        any      `json:"default,omitempty"`
	RequireRestart bool     `json:"require_restart,omitempty"`
}

type AuditEntry struct {
	ID         int64     `json:"id"`
	PluginID   string    `json:"plugin_id"`
	Tool       string    `json:"tool"`
	ArgsDigest string    `json:"args_digest"`
	ResultCode string    `json:"result_code"`
	Source     string    `json:"source"`
	DurationMS int64     `json:"duration_ms"`
	Nonce      string    `json:"nonce,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type ConfirmRequest struct {
	ID        string    `json:"id"`
	PluginID  string    `json:"plugin_id"`
	Tool      string    `json:"tool"`
	Title     string    `json:"title"`
	Summary   string    `json:"summary"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

type NotifyRequest struct {
	ID       string
	Title    string
	Body     string
	DeepLink string
	Silent   bool
}

type Event struct {
	PluginID string
	Kind     string // "status" | "audit" | "confirm"
	Payload  any
}

type Paths struct {
	UserData  string
	Cache     string
	Downloads string
	Logs      string
	Backups   string
}

type Vault interface {
	Get(key string) ([]byte, error)
	Set(key string, value []byte) error
	Delete(key string) error
	Has(key string) bool
}

type KVStore interface {
	GetPluginKV(ctx context.Context, pluginID, key string) (string, bool, error)
	SetPluginKV(ctx context.Context, pluginID, key, value string) error
	AppendAudit(ctx context.Context, entry AuditEntry) error
	ListAudit(ctx context.Context, pluginID string, limit int) ([]AuditEntry, error)
	ClearAudit(ctx context.Context, pluginID string) error
}

type Host interface {
	Vault() Vault
	KV() KVStore
	Paths() Paths
	Notify(req NotifyRequest)
	Toast(message string)
	Log() *slog.Logger
	Emit(ev Event)
}

// Plugin is the unified contract for builtin and future external plugins.
type Plugin interface {
	Meta() Meta
	Start(ctx context.Context, host Host) error
	Stop(ctx context.Context) error
	Status() Status
	Subscribe(fn func(Status)) (cancel func())
	Schema() []Field
	Config() map[string]any
	Configure(patch map[string]any) error
	Tools() []Tool
}
