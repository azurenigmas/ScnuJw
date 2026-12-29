package agentcfg

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

const maxBackupsPerFile = 10

// Manager probes, backs up, merges, removes, and undoes ScnuJw MCP entries across local agents.
type Manager struct {
	homeDir         string
	appDataDir      string
	localAppDataDir string
	backupDir       string
	exePath         string
	getenv          func(string) string
	specs           []agentSpec
	specMap         map[AgentID]agentSpec
}

// NewManager creates a Manager with OS defaults for any omitted Options fields.
func NewManager(opts Options) *Manager {
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	home := opts.HomeDir
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	appData := opts.AppDataDir
	if appData == "" {
		appData = getenv("APPDATA")
		if appData == "" && home != "" {
			appData = filepath.Join(home, "AppData", "Roaming")
		}
	}
	localAppData := opts.LocalAppDataDir
	if localAppData == "" {
		if opts.HomeDir == "" && opts.AppDataDir == "" {
			localAppData = getenv("LOCALAPPDATA")
		} else if opts.Getenv != nil {
			localAppData = getenv("LOCALAPPDATA")
		}
		if localAppData == "" && home != "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}
	}
	backupDir := opts.BackupDir
	if backupDir == "" {
		backupDir = filepath.Join(appData, "ScnuJw", "backups", "agents")
	}
	exe := opts.ExePath
	if exe == "" {
		exe, _ = os.Executable()
	}
	exe = NormalizeExePath(exe)

	specs := defaultSpecs()
	specMap := make(map[AgentID]agentSpec, len(specs))
	for _, s := range specs {
		specMap[s.id] = s
	}

	return &Manager{
		homeDir:         home,
		appDataDir:      appData,
		localAppDataDir: localAppData,
		backupDir:       backupDir,
		exePath:         exe,
		getenv:          getenv,
		specs:           specs,
		specMap:         specMap,
	}
}

func (m *Manager) pathCtx() pathContext {
	return pathContext{
		home:         m.homeDir,
		appData:      m.appDataDir,
		localAppData: m.localAppDataDir,
		getenv:       m.getenv,
	}
}

func envOrDefault(ctx pathContext, key, fallback string) string {
	if ctx.getenv != nil {
		if v := strings.TrimSpace(ctx.getenv(key)); v != "" {
			return filepath.Clean(v)
		}
	}
	return fallback
}

func dirExists(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func claudeDesktopMSIXDirs(localAppData string) []string {
	if strings.TrimSpace(localAppData) == "" {
		return nil
	}
	matches, err := filepath.Glob(filepath.Join(localAppData, "Packages", "Claude_*"))
	if err != nil || len(matches) == 0 {
		return nil
	}
	sort.Strings(matches)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if dirExists(m) {
			out = append(out, m)
		}
	}
	return out
}

func defaultSpecs() []agentSpec {
	return []agentSpec{
		{
			id:           AgentTraeCN,
			name:         "Trae CN",
			group:        GroupAuto,
			format:       FormatJSONC,
			containerKey: "mcpServers",
			entryStyle:   "standard",
			relPaths: func(ctx pathContext) []string {
				return []string{filepath.Join(ctx.appData, "Trae CN", "User", "mcp.json")}
			},
			defaultPath: func(ctx pathContext) string {
				return filepath.Join(ctx.appData, "Trae CN", "User", "mcp.json")
			},
			detectDirs: func(ctx pathContext) []string {
				return []string{
					filepath.Join(ctx.appData, "Trae CN", "User"),
					filepath.Join(ctx.appData, "Trae CN"),
				}
			},
		},
		{
			id:           AgentTrae,
			name:         "Trae",
			group:        GroupAuto,
			format:       FormatJSONC,
			containerKey: "mcpServers",
			entryStyle:   "standard",
			relPaths: func(ctx pathContext) []string {
				return []string{filepath.Join(ctx.appData, "Trae", "User", "mcp.json")}
			},
			defaultPath: func(ctx pathContext) string {
				return filepath.Join(ctx.appData, "Trae", "User", "mcp.json")
			},
			detectDirs: func(ctx pathContext) []string {
				return []string{
					filepath.Join(ctx.appData, "Trae", "User"),
					filepath.Join(ctx.appData, "Trae"),
				}
			},
		},
		{
			id:           AgentQoder,
			name:         "Qoder",
			group:        GroupAuto,
			format:       FormatJSON,
			containerKey: "mcpServers",
			entryStyle:   "standard",
			relPaths: func(ctx pathContext) []string {
				dir := envOrDefault(ctx, "QODER_CONFIG_DIR", filepath.Join(ctx.home, ".qoder"))
				return []string{filepath.Join(dir, "settings.json")}
			},
			defaultPath: func(ctx pathContext) string {
				dir := envOrDefault(ctx, "QODER_CONFIG_DIR", filepath.Join(ctx.home, ".qoder"))
				return filepath.Join(dir, "settings.json")
			},
			detectDirs: func(ctx pathContext) []string {
				dir := envOrDefault(ctx, "QODER_CONFIG_DIR", filepath.Join(ctx.home, ".qoder"))
				return []string{dir}
			},
		},
		{
			id:           AgentQoderCN,
			name:         "Qoder CN",
			group:        GroupAuto,
			format:       FormatJSON,
			containerKey: "mcpServers",
			entryStyle:   "standard",
			relPaths: func(ctx pathContext) []string {
				dir := envOrDefault(ctx, "QODERCN_CONFIG_DIR", filepath.Join(ctx.home, ".qoder-cn"))
				return []string{filepath.Join(dir, "settings.json")}
			},
			defaultPath: func(ctx pathContext) string {
				dir := envOrDefault(ctx, "QODERCN_CONFIG_DIR", filepath.Join(ctx.home, ".qoder-cn"))
				return filepath.Join(dir, "settings.json")
			},
			detectDirs: func(ctx pathContext) []string {
				dir := envOrDefault(ctx, "QODERCN_CONFIG_DIR", filepath.Join(ctx.home, ".qoder-cn"))
				return []string{dir}
			},
		},
		{
			id:             AgentWorkBuddy,
			name:           "WorkBuddy",
			group:          GroupAuto,
			format:         FormatJSON,
			containerKey:   "mcpServers",
			entryStyle:     "standard",
			postImportHint: "导入后请在 WorkBuddy 的 MCP 列表中开启并信任 scnujw-moodle",
			relPaths: func(ctx pathContext) []string {
				dir := envOrDefault(ctx, "WORKBUDDY_CONFIG_DIR", filepath.Join(ctx.home, ".workbuddy"))
				return []string{filepath.Join(dir, "mcp.json")}
			},
			defaultPath: func(ctx pathContext) string {
				dir := envOrDefault(ctx, "WORKBUDDY_CONFIG_DIR", filepath.Join(ctx.home, ".workbuddy"))
				return filepath.Join(dir, "mcp.json")
			},
			detectDirs: func(ctx pathContext) []string {
				dir := envOrDefault(ctx, "WORKBUDDY_CONFIG_DIR", filepath.Join(ctx.home, ".workbuddy"))
				return []string{dir}
			},
		},
		{
			id:             AgentWorkBuddyAI,
			name:           "WorkBuddy AI",
			group:          GroupAuto,
			format:         FormatJSON,
			containerKey:   "mcpServers",
			entryStyle:     "standard",
			postImportHint: "导入后请在 WorkBuddy AI 的 MCP 列表中开启并信任 scnujw-moodle",
			relPaths: func(ctx pathContext) []string {
				dir := envOrDefault(ctx, "WORKBUDDY_AI_CONFIG_DIR", filepath.Join(ctx.home, ".workbuddy-ai"))
				return []string{filepath.Join(dir, "mcp.json")}
			},
			defaultPath: func(ctx pathContext) string {
				dir := envOrDefault(ctx, "WORKBUDDY_AI_CONFIG_DIR", filepath.Join(ctx.home, ".workbuddy-ai"))
				return filepath.Join(dir, "mcp.json")
			},
			detectDirs: func(ctx pathContext) []string {
				dir := envOrDefault(ctx, "WORKBUDDY_AI_CONFIG_DIR", filepath.Join(ctx.home, ".workbuddy-ai"))
				return []string{dir}
			},
		},
		{
			id:           AgentCodeBuddy,
			name:         "CodeBuddy Code",
			group:        GroupAuto,
			format:       FormatJSON,
			containerKey: "mcpServers",
			entryStyle:   "standard",
			relPaths: func(ctx pathContext) []string {
				dir := envOrDefault(ctx, "CODEBUDDY_CONFIG_DIR", filepath.Join(ctx.home, ".codebuddy"))
				return []string{
					filepath.Join(dir, ".mcp.json"),
					filepath.Join(dir, "mcp.json"),
					filepath.Join(ctx.home, ".codebuddy.json"),
				}
			},
			defaultPath: func(ctx pathContext) string {
				envDir := ""
				if ctx.getenv != nil {
					envDir = strings.TrimSpace(ctx.getenv("CODEBUDDY_CONFIG_DIR"))
				}
				if envDir != "" {
					return filepath.Join(filepath.Clean(envDir), ".mcp.json")
				}
				dir := filepath.Join(ctx.home, ".codebuddy")
				if dirExists(dir) {
					return filepath.Join(dir, ".mcp.json")
				}
				return filepath.Join(ctx.home, ".codebuddy.json")
			},
			detectDirs: func(ctx pathContext) []string {
				dir := envOrDefault(ctx, "CODEBUDDY_CONFIG_DIR", filepath.Join(ctx.home, ".codebuddy"))
				return []string{dir}
			},
		},
		{
			id:           AgentVSCode,
			name:         "VS Code",
			group:        GroupAuto,
			format:       FormatJSONC,
			containerKey: "servers",
			entryStyle:   "claude",
			relPaths: func(ctx pathContext) []string {
				return []string{filepath.Join(ctx.appData, "Code", "User", "mcp.json")}
			},
			defaultPath: func(ctx pathContext) string {
				return filepath.Join(ctx.appData, "Code", "User", "mcp.json")
			},
			detectDirs: func(ctx pathContext) []string {
				return []string{
					filepath.Join(ctx.appData, "Code", "User"),
					filepath.Join(ctx.appData, "Code"),
				}
			},
		},
		{
			id:           AgentClaudeDesktop,
			name:         "Claude Desktop",
			group:        GroupAuto,
			format:       FormatJSON,
			containerKey: "mcpServers",
			entryStyle:   "standard",
			relPaths: func(ctx pathContext) []string {
				paths := []string{filepath.Join(ctx.appData, "Claude", "claude_desktop_config.json")}
				for _, pkg := range claudeDesktopMSIXDirs(ctx.localAppData) {
					paths = append(paths, filepath.Join(pkg, "LocalCache", "Roaming", "Claude", "claude_desktop_config.json"))
				}
				return paths
			},
			defaultPath: func(ctx pathContext) string {
				stdDir := filepath.Join(ctx.appData, "Claude")
				if dirExists(stdDir) {
					return filepath.Join(stdDir, "claude_desktop_config.json")
				}
				if pkgs := claudeDesktopMSIXDirs(ctx.localAppData); len(pkgs) > 0 {
					return filepath.Join(pkgs[0], "LocalCache", "Roaming", "Claude", "claude_desktop_config.json")
				}
				return filepath.Join(stdDir, "claude_desktop_config.json")
			},
			detectDirs: func(ctx pathContext) []string {
				dirs := []string{filepath.Join(ctx.appData, "Claude")}
				for _, pkg := range claudeDesktopMSIXDirs(ctx.localAppData) {
					dirs = append(dirs, filepath.Join(pkg, "LocalCache", "Roaming", "Claude"), pkg)
				}
				return dirs
			},
		},
		{
			id:           AgentCursor,
			name:         "Cursor",
			group:        GroupAuto,
			format:       FormatJSON,
			containerKey: "mcpServers",
			entryStyle:   "standard",
			relPaths: func(ctx pathContext) []string {
				return []string{filepath.Join(ctx.home, ".cursor", "mcp.json")}
			},
			defaultPath: func(ctx pathContext) string {
				return filepath.Join(ctx.home, ".cursor", "mcp.json")
			},
			detectDirs: func(ctx pathContext) []string {
				return []string{filepath.Join(ctx.home, ".cursor")}
			},
		},
		{
			id:           AgentClaudeCode,
			name:         "Claude Code",
			group:        GroupAuto,
			format:       FormatJSON,
			containerKey: "mcpServers",
			entryStyle:   "claude",
			relPaths: func(ctx pathContext) []string {
				if ctx.getenv != nil {
					if cfgDir := strings.TrimSpace(ctx.getenv("CLAUDE_CONFIG_DIR")); cfgDir != "" {
						return []string{filepath.Join(filepath.Clean(cfgDir), ".claude.json")}
					}
				}
				return []string{filepath.Join(ctx.home, ".claude.json")}
			},
			defaultPath: func(ctx pathContext) string {
				if ctx.getenv != nil {
					if cfgDir := strings.TrimSpace(ctx.getenv("CLAUDE_CONFIG_DIR")); cfgDir != "" {
						return filepath.Join(filepath.Clean(cfgDir), ".claude.json")
					}
				}
				return filepath.Join(ctx.home, ".claude.json")
			},
			detectDirs: func(ctx pathContext) []string {
				if ctx.getenv != nil {
					if cfgDir := strings.TrimSpace(ctx.getenv("CLAUDE_CONFIG_DIR")); cfgDir != "" {
						return []string{filepath.Clean(cfgDir)}
					}
				}
				return []string{filepath.Join(ctx.home, ".claude")}
			},
		},
		{
			id:     AgentCodex,
			name:   "Codex",
			group:  GroupAuto,
			format: FormatTOML,
			relPaths: func(ctx pathContext) []string {
				dir := envOrDefault(ctx, "CODEX_HOME", filepath.Join(ctx.home, ".codex"))
				return []string{filepath.Join(dir, "config.toml")}
			},
			defaultPath: func(ctx pathContext) string {
				dir := envOrDefault(ctx, "CODEX_HOME", filepath.Join(ctx.home, ".codex"))
				return filepath.Join(dir, "config.toml")
			},
			detectDirs: func(ctx pathContext) []string {
				dir := envOrDefault(ctx, "CODEX_HOME", filepath.Join(ctx.home, ".codex"))
				return []string{dir}
			},
		},
		{
			id:           AgentAntigravity,
			name:         "Antigravity",
			group:        GroupAuto,
			format:       FormatJSON,
			containerKey: "mcpServers",
			entryStyle:   "standard",
			relPaths: func(ctx pathContext) []string {
				return []string{
					filepath.Join(ctx.home, ".gemini", "config", "mcp_config.json"),
					filepath.Join(ctx.home, ".gemini", "antigravity", "mcp_config.json"),
				}
			},
			defaultPath: func(ctx pathContext) string {
				primaryDir := filepath.Join(ctx.home, ".gemini", "config")
				if dirExists(primaryDir) {
					return filepath.Join(primaryDir, "mcp_config.json")
				}
				legacyDir := filepath.Join(ctx.home, ".gemini", "antigravity")
				if dirExists(legacyDir) {
					return filepath.Join(legacyDir, "mcp_config.json")
				}
				return filepath.Join(primaryDir, "mcp_config.json")
			},
			detectDirs: func(ctx pathContext) []string {
				return []string{
					filepath.Join(ctx.home, ".gemini", "config"),
					filepath.Join(ctx.home, ".gemini", "antigravity"),
				}
			},
		},
		{
			id:           AgentGeminiCLI,
			name:         "Gemini CLI",
			group:        GroupAuto,
			format:       FormatJSON,
			containerKey: "mcpServers",
			entryStyle:   "standard",
			relPaths: func(ctx pathContext) []string {
				return []string{filepath.Join(ctx.home, ".gemini", "settings.json")}
			},
			defaultPath: func(ctx pathContext) string {
				return filepath.Join(ctx.home, ".gemini", "settings.json")
			},
			detectDirs: func(ctx pathContext) []string {
				return []string{filepath.Join(ctx.home, ".gemini")}
			},
		},
		{
			id:           AgentOpenCode,
			name:         "OpenCode",
			group:        GroupAuto,
			format:       FormatJSONC,
			containerKey: "mcp",
			entryStyle:   "opencode",
			relPaths: func(ctx pathContext) []string {
				return []string{
					filepath.Join(ctx.home, ".config", "opencode", "opencode.jsonc"),
					filepath.Join(ctx.home, ".config", "opencode", "opencode.json"),
				}
			},
			defaultPath: func(ctx pathContext) string {
				return filepath.Join(ctx.home, ".config", "opencode", "opencode.json")
			},
			detectDirs: func(ctx pathContext) []string {
				return []string{filepath.Join(ctx.home, ".config", "opencode")}
			},
		},
		{
			id:           AgentWindsurf,
			name:         "Windsurf",
			group:        GroupAuto,
			format:       FormatJSON,
			containerKey: "mcpServers",
			entryStyle:   "standard",
			relPaths: func(ctx pathContext) []string {
				return []string{filepath.Join(ctx.home, ".codeium", "windsurf", "mcp_config.json")}
			},
			defaultPath: func(ctx pathContext) string {
				return filepath.Join(ctx.home, ".codeium", "windsurf", "mcp_config.json")
			},
			detectDirs: func(ctx pathContext) []string {
				return []string{filepath.Join(ctx.home, ".codeium", "windsurf")}
			},
		},
		{
			id:           AgentDoubaoWork,
			name:         "豆包工作",
			group:        GroupGuided,
			format:       FormatSkillPack,
			manualOnly:   true,
			manualDetail: "豆包工作通过技能包或配置口令接入本地能力",
		},
		{
			id:         AgentCherryStudio,
			name:       "Cherry Studio",
			group:      GroupGuided,
			format:     FormatManual,
			manualOnly: true,
		},
		{
			id:         AgentT3Code,
			name:       "T3 Code",
			group:      GroupGuided,
			format:     FormatManual,
			manualOnly: true,
		},
	}
}

// NormalizeExePath removes Windows extended-length \\?\ prefixes and cleans the path.
func NormalizeExePath(path string) string {
	p := strings.TrimSpace(path)
	if strings.HasPrefix(p, `\\?\UNC\`) {
		p = `\\` + strings.TrimPrefix(p, `\\?\UNC\`)
	} else if strings.HasPrefix(p, `\\?\`) {
		p = strings.TrimPrefix(p, `\\?\`)
	}
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}

// GenericJSONSnippet returns a copy-ready standard mcpServers JSON snippet.
func GenericJSONSnippet(exePath string) string {
	exe := NormalizeExePath(exePath)
	obj := map[string]any{
		"mcpServers": map[string]any{
			ServerEntryName: map[string]any{
				"command": exe,
				"args":    []string{"mcp", "moodle"},
			},
		},
	}
	b, _ := json.MarshalIndent(obj, "", "  ")
	return string(b)
}

// DetectAll probes every known local agent configuration.
func (m *Manager) DetectAll() []AgentInfo {
	out := make([]AgentInfo, 0, len(m.specs))
	for _, sp := range m.specs {
		info, _ := m.detectSpec(sp)
		out = append(out, info)
	}
	return out
}

// Detect probes a single agent by ID.
func (m *Manager) Detect(id AgentID) (AgentInfo, error) {
	sp, ok := m.specMap[id]
	if !ok {
		return AgentInfo{}, fmt.Errorf("unknown agent %q", id)
	}
	return m.detectSpec(sp)
}

func (m *Manager) resolveConfigPath(sp agentSpec) (string, bool) {
	if sp.manualOnly {
		return "", false
	}
	pctx := m.pathCtx()
	for _, candidate := range sp.relPaths(pctx) {
		if _, err := os.Stat(candidate); err == nil {
			return candidate, true
		}
	}
	return sp.defaultPath(pctx), false
}

func (m *Manager) hasProductDir(sp agentSpec) bool {
	if sp.detectDirs == nil {
		return false
	}
	pctx := m.pathCtx()
	for _, d := range sp.detectDirs(pctx) {
		if dirExists(d) {
			return true
		}
	}
	return false
}

func buildSnippetForSpec(sp agentSpec, exePath string) string {
	switch sp.format {
	case FormatTOML:
		return GenericTOMLSnippet(exePath)
	case FormatSkillPack:
		return DoubaoSetupPrompt(exePath)
	case FormatManual:
		return GenericJSONSnippet(exePath)
	default:
		key := sp.containerKey
		if key == "" {
			key = "mcpServers"
		}
		obj := map[string]any{
			key: map[string]any{
				ServerEntryName: buildJSONEntry(sp.entryStyle, exePath),
			},
		}
		b, _ := json.MarshalIndent(obj, "", "  ")
		return string(b)
	}
}

func (m *Manager) detectSpec(sp agentSpec) (AgentInfo, error) {
	group := sp.group
	if group == "" {
		if sp.manualOnly {
			group = GroupGuided
		} else {
			group = GroupAuto
		}
	}
	info := AgentInfo{
		ID:             sp.id,
		Name:           sp.name,
		Group:          group,
		Format:         sp.format,
		ManualOnly:     sp.manualOnly,
		PostImportHint: sp.postImportHint,
		Snippet:        buildSnippetForSpec(sp, m.exePath),
	}
	if sp.manualOnly {
		info.State = StateManualOnly
		if sp.manualDetail != "" {
			info.Detail = sp.manualDetail
		} else {
			info.Detail = "请复制配置片段并在客户端设置中手动添加"
		}
		return info, nil
	}

	cfgPath, exists := m.resolveConfigPath(sp)
	info.ConfigPath = cfgPath
	info.Detected = exists || m.hasProductDir(sp)
	if !exists {
		if info.Detected {
			info.State = StateNotConfigured
			info.Detail = "已检测到客户端，尚未导入"
		} else {
			info.State = StateNotInstalled
			info.Detail = "未检测到配置文件"
		}
		return info, nil
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		info.State = StateConfigInvalid
		info.Detail = "无法读取配置文件"
		return info, err
	}

	if sp.format == FormatTOML {
		return m.detectTOML(info, string(raw)), nil
	}
	return m.detectJSON(info, sp, raw), nil
}

func (m *Manager) detectTOML(info AgentInfo, content string) AgentInfo {
	if err := validateCodexSyntax(content); err != nil {
		info.State = StateConfigInvalid
		info.Detail = err.Error()
		return info
	}
	_, _, block, _, found := findCodexBlock(content)
	if !found {
		info.State = StateNotConfigured
		info.Detail = "尚未导入"
		return info
	}
	cmd, args, ok := parseCodexBlock(block)
	if !ok {
		info.State = StateConflict
		info.Detail = "已有同名配置块但无法解析"
		return info
	}
	info.ExistingExe = cmd
	return m.classifyEntry(info, cmd, args)
}

func (m *Manager) detectJSON(info AgentInfo, sp agentSpec, raw []byte) AgentInfo {
	root, err := parseJSONObject(raw, sp.format == FormatJSONC)
	if err != nil {
		info.State = StateConfigInvalid
		info.Detail = "配置文件 JSON 解析失败"
		return info
	}
	containerRaw, exists := root[sp.containerKey]
	if !exists {
		info.State = StateNotConfigured
		info.Detail = "尚未导入"
		return info
	}
	var container map[string]json.RawMessage
	if err := json.Unmarshal(containerRaw, &container); err != nil {
		info.State = StateConfigInvalid
		info.Detail = fmt.Sprintf("%s 字段不是 JSON 对象", sp.containerKey)
		return info
	}
	entryRaw, found := container[ServerEntryName]
	if !found {
		info.State = StateNotConfigured
		info.Detail = "尚未导入"
		return info
	}

	cmd, args, ok := extractEntryCommand(sp.entryStyle, entryRaw)
	if !ok {
		info.State = StateConflict
		info.Detail = "已有同名条目但结构不兼容"
		return info
	}
	info.ExistingExe = cmd
	return m.classifyEntry(info, cmd, args)
}

func (m *Manager) classifyEntry(info AgentInfo, cmd string, args []string) AgentInfo {
	normExisting := NormalizeExePath(cmd)
	normCurrent := NormalizeExePath(m.exePath)
	expectedArgs := []string{"mcp", "moodle"}

	if slices.Equal(args, expectedArgs) {
		if pathsEqual(normExisting, normCurrent) {
			info.State = StateUpToDate
			info.Detail = "已导入且为最新路径"
			return info
		}
		if looksLikeScnuJwExe(normExisting) {
			info.State = StateNeedsUpdate
			info.NeedsUpdate = true
			info.Detail = "可执行文件路径已变更，可更新"
			return info
		}
	}
	info.State = StateConflict
	info.Detail = "已存在不同内容的同名条目"
	return info
}

// Import merges the ScnuJw MCP entry idempotently into the agent's config file.
// Conflicts are never silently overwritten unless force is true.
func (m *Manager) Import(id AgentID, force bool) (ApplyResult, error) {
	sp, ok := m.specMap[id]
	if !ok {
		return ApplyResult{}, fmt.Errorf("unknown agent %q", id)
	}
	if sp.manualOnly {
		return ApplyResult{AgentID: id, State: StateManualOnly}, errors.New("agent only supports manual import")
	}

	info, err := m.detectSpec(sp)
	if err != nil && info.State == StateConfigInvalid {
		return ApplyResult{AgentID: id, State: StateConfigInvalid}, err
	}
	if info.State == StateConfigInvalid {
		return ApplyResult{AgentID: id, State: StateConfigInvalid}, errors.New(info.Detail)
	}
	if info.State == StateUpToDate {
		return ApplyResult{
			AgentID: id,
			State:   StateUpToDate,
			Changed: false,
			Message: "配置已是最新，无需改动",
		}, nil
	}
	if info.State == StateConflict && !force {
		return ApplyResult{
			AgentID: id,
			State:   StateConflict,
			Changed: false,
			Message: "检测到同名冲突条目，未覆盖",
		}, errors.New("conflict with existing mcp entry")
	}

	cfgPath := info.ConfigPath
	hadFile := false
	var origRaw []byte
	if b, readErr := os.ReadFile(cfgPath); readErr == nil {
		hadFile = true
		origRaw = b
	}

	var backupPath string
	if hadFile {
		bp, err := m.createBackup(id, cfgPath, origRaw)
		if err != nil {
			return ApplyResult{}, fmt.Errorf("backup config: %w", err)
		}
		backupPath = bp
	}

	res := ApplyResult{
		AgentID:    id,
		State:      StateUpToDate,
		Changed:    true,
		BackupPath: backupPath,
		Message:    "已导入 ScnuJw MCP 配置",
	}
	snap := UndoSnapshot{
		AgentID:      id,
		ConfigPath:   cfgPath,
		Format:       sp.format,
		ContainerKey: sp.containerKey,
		HadFile:      hadFile,
		CreatedAt:    time.Now(),
	}

	if sp.format == FormatTOML {
		_, _, prevBlock, _, found := findCodexBlock(string(origRaw))
		snap.HadEntry = found
		snap.PrevTOMLBlock = prevBlock
		updated := upsertCodexBlock(string(origRaw), GenericTOMLSnippet(m.exePath))
		if err := atomicWriteFile(cfgPath, []byte(updated), 0o600); err != nil {
			return ApplyResult{}, err
		}
		if err := m.verifyFile(sp, cfgPath); err != nil {
			return ApplyResult{}, fmt.Errorf("verify written TOML: %w", err)
		}
	} else {
		if sp.format == FormatJSONC && hasJSONComments(origRaw) {
			res.Warning = "原 JSONC 含注释，已先备份至本地备份目录"
		}
		root, err := parseJSONObject(origRaw, sp.format == FormatJSONC)
		if err != nil {
			return ApplyResult{}, err
		}
		container := make(map[string]json.RawMessage)
		if rawC, exists := root[sp.containerKey]; exists {
			if err := json.Unmarshal(rawC, &container); err != nil {
				return ApplyResult{}, err
			}
		}
		if prev, exists := container[ServerEntryName]; exists {
			snap.HadEntry = true
			snap.PrevJSONEntry = append([]byte(nil), prev...)
		}
		entryBytes, err := json.Marshal(buildJSONEntry(sp.entryStyle, m.exePath))
		if err != nil {
			return ApplyResult{}, err
		}
		container[ServerEntryName] = entryBytes
		updatedContainer, err := json.Marshal(container)
		if err != nil {
			return ApplyResult{}, err
		}
		root[sp.containerKey] = updatedContainer
		out, err := marshalPrettyRoot(root)
		if err != nil {
			return ApplyResult{}, err
		}
		if err := atomicWriteFile(cfgPath, out, 0o600); err != nil {
			return ApplyResult{}, err
		}
		if err := m.verifyFile(sp, cfgPath); err != nil {
			return ApplyResult{}, fmt.Errorf("verify written JSON: %w", err)
		}
	}

	res.Snapshot = snap
	return res, nil
}

// Remove deletes only the ScnuJw MCP entry/block from the agent configuration.
// Conflicts are not removed unless force is true.
func (m *Manager) Remove(id AgentID, force bool) (ApplyResult, error) {
	sp, ok := m.specMap[id]
	if !ok {
		return ApplyResult{}, fmt.Errorf("unknown agent %q", id)
	}
	if sp.manualOnly {
		return ApplyResult{AgentID: id, State: StateManualOnly}, errors.New("agent only supports manual management")
	}
	info, err := m.detectSpec(sp)
	if err != nil && info.State == StateConfigInvalid {
		return ApplyResult{AgentID: id, State: StateConfigInvalid}, err
	}
	if info.State == StateNotInstalled || info.State == StateNotConfigured {
		return ApplyResult{
			AgentID: id,
			State:   info.State,
			Changed: false,
			Message: "未找到需要移除的条目",
		}, nil
	}
	if info.State == StateConflict && !force {
		return ApplyResult{
			AgentID: id,
			State:   StateConflict,
			Changed: false,
			Message: "检测到同名冲突条目，未移除",
		}, errors.New("conflict with existing mcp entry")
	}

	cfgPath := info.ConfigPath
	origRaw, err := os.ReadFile(cfgPath)
	if err != nil {
		return ApplyResult{}, err
	}
	backupPath, err := m.createBackup(id, cfgPath, origRaw)
	if err != nil {
		return ApplyResult{}, fmt.Errorf("backup config: %w", err)
	}

	snap := UndoSnapshot{
		AgentID:      id,
		ConfigPath:   cfgPath,
		Format:       sp.format,
		ContainerKey: sp.containerKey,
		HadFile:      true,
		HadEntry:     true,
		CreatedAt:    time.Now(),
	}

	res := ApplyResult{
		AgentID:    id,
		State:      StateNotConfigured,
		Changed:    true,
		BackupPath: backupPath,
		Message:    "已移除 ScnuJw MCP 配置",
	}

	if sp.format == FormatTOML {
		updated, prevBlock, found := removeCodexBlock(string(origRaw))
		if !found {
			res.Changed = false
			return res, nil
		}
		snap.PrevTOMLBlock = prevBlock
		if err := atomicWriteFile(cfgPath, []byte(updated), 0o600); err != nil {
			return ApplyResult{}, err
		}
	} else {
		if sp.format == FormatJSONC && hasJSONComments(origRaw) {
			res.Warning = "原 JSONC 含注释，已先备份至本地备份目录"
		}
		root, err := parseJSONObject(origRaw, sp.format == FormatJSONC)
		if err != nil {
			return ApplyResult{}, err
		}
		var container map[string]json.RawMessage
		if err := json.Unmarshal(root[sp.containerKey], &container); err != nil {
			return ApplyResult{}, err
		}
		prev, exists := container[ServerEntryName]
		if !exists {
			res.Changed = false
			return res, nil
		}
		snap.PrevJSONEntry = append([]byte(nil), prev...)
		delete(container, ServerEntryName)
		updatedContainer, err := json.Marshal(container)
		if err != nil {
			return ApplyResult{}, err
		}
		root[sp.containerKey] = updatedContainer
		out, err := marshalPrettyRoot(root)
		if err != nil {
			return ApplyResult{}, err
		}
		if err := atomicWriteFile(cfgPath, out, 0o600); err != nil {
			return ApplyResult{}, err
		}
	}

	res.Snapshot = snap
	return res, nil
}

// Undo restores ONLY the single entry/block recorded in snap without reverting unrelated edits.
func (m *Manager) Undo(snap UndoSnapshot) error {
	if snap.ConfigPath == "" {
		return errors.New("empty undo snapshot path")
	}

	if !snap.HadFile && !snap.HadEntry {
		// We created the file solely for this entry; remove only our entry (delete file if now empty).
		raw, err := os.ReadFile(snap.ConfigPath)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if snap.Format == FormatTOML {
			updated, _, _ := removeCodexBlock(string(raw))
			if strings.TrimSpace(updated) == "" {
				return os.Remove(snap.ConfigPath)
			}
			return atomicWriteFile(snap.ConfigPath, []byte(updated), 0o600)
		}
		root, err := parseJSONObject(raw, snap.Format == FormatJSONC)
		if err != nil {
			return err
		}
		var container map[string]json.RawMessage
		if rawC, ok := root[snap.ContainerKey]; ok && json.Unmarshal(rawC, &container) == nil {
			delete(container, ServerEntryName)
			if len(container) == 0 && len(root) == 1 {
				return os.Remove(snap.ConfigPath)
			}
			updatedC, _ := json.Marshal(container)
			root[snap.ContainerKey] = updatedC
		}
		out, err := marshalPrettyRoot(root)
		if err != nil {
			return err
		}
		return atomicWriteFile(snap.ConfigPath, out, 0o600)
	}

	var curRaw []byte
	if b, err := os.ReadFile(snap.ConfigPath); err == nil {
		curRaw = b
	} else if !os.IsNotExist(err) {
		return err
	}

	if snap.Format == FormatTOML {
		var updated string
		if snap.HadEntry {
			updated = upsertCodexBlock(string(curRaw), snap.PrevTOMLBlock)
		} else {
			updated, _, _ = removeCodexBlock(string(curRaw))
		}
		return atomicWriteFile(snap.ConfigPath, []byte(updated), 0o600)
	}

	root, err := parseJSONObject(curRaw, snap.Format == FormatJSONC)
	if err != nil {
		return err
	}
	container := make(map[string]json.RawMessage)
	if rawC, exists := root[snap.ContainerKey]; exists {
		if err := json.Unmarshal(rawC, &container); err != nil {
			return err
		}
	}
	if snap.HadEntry && len(snap.PrevJSONEntry) > 0 {
		container[ServerEntryName] = snap.PrevJSONEntry
	} else {
		delete(container, ServerEntryName)
	}
	updatedC, err := json.Marshal(container)
	if err != nil {
		return err
	}
	root[snap.ContainerKey] = updatedC
	out, err := marshalPrettyRoot(root)
	if err != nil {
		return err
	}
	return atomicWriteFile(snap.ConfigPath, out, 0o600)
}

func (m *Manager) verifyFile(sp agentSpec, cfgPath string) error {
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return err
	}
	if sp.format == FormatTOML {
		return validateCodexSyntax(string(raw))
	}
	_, err = parseJSONObject(raw, sp.format == FormatJSONC)
	return err
}

func (m *Manager) createBackup(id AgentID, cfgPath string, data []byte) (string, error) {
	dir := filepath.Join(m.backupDir, string(id))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	base := filepath.Base(cfgPath)
	ts := time.Now().UTC().Format("20060102-150405")
	dest := filepath.Join(dir, fmt.Sprintf("%s.%s.bak", base, ts))
	if _, err := os.Stat(dest); err == nil {
		for i := 1; i < 1000; i++ {
			cand := filepath.Join(dir, fmt.Sprintf("%s.%s-%03d.bak", base, ts, i))
			if _, err := os.Stat(cand); os.IsNotExist(err) {
				dest = cand
				break
			}
		}
	}
	if err := os.WriteFile(dest, data, 0o600); err != nil {
		return "", err
	}
	m.pruneBackups(dir, base+".")
	return dest, nil
}

func (m *Manager) pruneBackups(dir, prefix string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var matching []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), prefix) && strings.HasSuffix(e.Name(), ".bak") {
			matching = append(matching, e.Name())
		}
	}
	sort.Strings(matching)
	if len(matching) <= maxBackupsPerFile {
		return
	}
	for _, old := range matching[:len(matching)-maxBackupsPerFile] {
		_ = os.Remove(filepath.Join(dir, old))
	}
}

func buildJSONEntry(style, exePath string) map[string]any {
	exe := NormalizeExePath(exePath)
	switch style {
	case "claude":
		return map[string]any{
			"type":    "stdio",
			"command": exe,
			"args":    []string{"mcp", "moodle"},
		}
	case "opencode":
		return map[string]any{
			"type":    "local",
			"command": []string{exe, "mcp", "moodle"},
			"enabled": true,
		}
	default:
		return map[string]any{
			"command": exe,
			"args":    []string{"mcp", "moodle"},
		}
	}
}

func extractEntryCommand(style string, raw json.RawMessage) (string, []string, bool) {
	if style == "opencode" {
		var entry struct {
			Type    string   `json:"type"`
			Command []string `json:"command"`
			Enabled *bool    `json:"enabled"`
		}
		if err := json.Unmarshal(raw, &entry); err != nil || len(entry.Command) == 0 {
			return "", nil, false
		}
		return entry.Command[0], entry.Command[1:], true
	}
	var entry struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
	}
	if err := json.Unmarshal(raw, &entry); err != nil || entry.Command == "" {
		return "", nil, false
	}
	return entry.Command, entry.Args, true
}

func parseJSONObject(raw []byte, stripComments bool) (map[string]json.RawMessage, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return make(map[string]json.RawMessage), nil
	}
	data := raw
	if stripComments {
		data = StripJSONC(raw)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	if root == nil {
		root = make(map[string]json.RawMessage)
	}
	return root, nil
}

func marshalPrettyRoot(root map[string]json.RawMessage) ([]byte, error) {
	// Re-decode into map[string]any with UseNumber so nested containers are pretty-printed
	// cleanly with 2 spaces without losing numeric precision.
	generic := make(map[string]any, len(root))
	for k, v := range root {
		dec := json.NewDecoder(bytes.NewReader(v))
		dec.UseNumber()
		var val any
		if err := dec.Decode(&val); err != nil {
			return nil, err
		}
		generic[k] = val
	}
	b, err := json.MarshalIndent(generic, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".scnujw-tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		// Chmod may be a no-op on Windows; ignore only if unsupported.
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func pathsEqual(a, b string) bool {
	if a == "" || b == "" {
		return a == b
	}
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func looksLikeScnuJwExe(p string) bool {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(p, `\`, "/")))
	return base == "scnujw.exe" || base == "scnujw"
}
