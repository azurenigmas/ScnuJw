package agentcfg

import "time"

// ServerEntryName is the unified MCP server identifier across all agents.
const ServerEntryName = "scnujw-moodle"

// AgentID identifies a supported local AI agent client.
type AgentID string

const (
	AgentTraeCN        AgentID = "trae-cn"
	AgentTrae          AgentID = "trae"
	AgentQoder         AgentID = "qoder"
	AgentQoderCN       AgentID = "qoder-cn"
	AgentWorkBuddy     AgentID = "workbuddy"
	AgentWorkBuddyAI   AgentID = "workbuddy-ai"
	AgentCodeBuddy     AgentID = "codebuddy"
	AgentVSCode        AgentID = "vscode"
	AgentClaudeDesktop AgentID = "claude-desktop"
	AgentCursor        AgentID = "cursor"
	AgentClaudeCode    AgentID = "claude-code"
	AgentCodex         AgentID = "codex"
	AgentAntigravity   AgentID = "antigravity"
	AgentGeminiCLI     AgentID = "gemini-cli"
	AgentOpenCode      AgentID = "opencode"
	AgentWindsurf      AgentID = "windsurf"
	AgentDoubaoWork    AgentID = "doubao-work"
	AgentCherryStudio  AgentID = "cherry-studio"
	AgentT3Code        AgentID = "t3-code"
)

// Client grouping constants for UI presentation.
const (
	GroupAuto   = "auto"
	GroupGuided = "guided"
)

// Format identifies the configuration file format used by an agent.
type Format string

const (
	FormatJSON      Format = "json"
	FormatJSONC     Format = "jsonc"
	FormatTOML      Format = "toml"
	FormatManual    Format = "manual"
	FormatSkillPack Format = "skill-pack"
)

// State describes the detected MCP integration state for an agent.
type State string

const (
	StateNotInstalled  State = "not_installed"
	StateNotConfigured State = "not_configured"
	StateUpToDate      State = "up_to_date"
	StateNeedsUpdate   State = "needs_update"
	StateConflict      State = "conflict"
	StateConfigInvalid State = "config_invalid"
	StateManualOnly    State = "manual_only"
)

// AgentInfo reports the probed status of a single local agent.
type AgentInfo struct {
	ID             AgentID `json:"id"`
	Name           string  `json:"name"`
	Group          string  `json:"group"`
	Detected       bool    `json:"detected"`
	ConfigPath     string  `json:"config_path,omitempty"`
	Format         Format  `json:"format"`
	ManualOnly     bool    `json:"manual_only"`
	State          State   `json:"state"`
	ExistingExe    string  `json:"existing_exe,omitempty"`
	NeedsUpdate    bool    `json:"needs_update"`
	Detail         string  `json:"detail,omitempty"`
	PostImportHint string  `json:"post_import_hint,omitempty"`
	Snippet        string  `json:"snippet,omitempty"`
}

// UndoSnapshot stores only the single entry/block needed to undo an Import or Remove
// without reverting unrelated edits made to the configuration file afterward.
type UndoSnapshot struct {
	AgentID       AgentID   `json:"agent_id"`
	ConfigPath    string    `json:"config_path"`
	Format        Format    `json:"format"`
	ContainerKey  string    `json:"container_key,omitempty"` // "mcpServers", "servers", or "mcp"
	HadFile       bool      `json:"had_file"`
	HadEntry      bool      `json:"had_entry"`
	PrevJSONEntry []byte    `json:"prev_json_entry,omitempty"`
	PrevTOMLBlock string    `json:"prev_toml_block,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// ApplyResult summarizes the outcome of Import or Remove.
type ApplyResult struct {
	AgentID    AgentID      `json:"agent_id"`
	State      State        `json:"state"`
	Changed    bool         `json:"changed"`
	BackupPath string       `json:"backup_path,omitempty"`
	Snapshot   UndoSnapshot `json:"snapshot"`
	Message    string       `json:"message"`
	Warning    string       `json:"warning,omitempty"`
}

// Options overrides default OS paths and executable location (primarily for tests).
type Options struct {
	HomeDir         string
	AppDataDir      string
	LocalAppDataDir string
	BackupDir       string
	ExePath         string
	Getenv          func(string) string
}

type pathContext struct {
	home         string
	appData      string
	localAppData string
	getenv       func(string) string
}

type agentSpec struct {
	id             AgentID
	name           string
	group          string
	format         Format
	manualOnly     bool
	containerKey   string // JSON top-level key ("mcpServers", "servers", or "mcp")
	entryStyle     string // "standard" | "claude" | "opencode"
	postImportHint string
	manualDetail   string
	relPaths       func(ctx pathContext) []string
	defaultPath    func(ctx pathContext) string
	detectDirs     func(ctx pathContext) []string
}
