package agentcfg

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestManagerWithEnv(t *testing.T, exe string, env map[string]string) (*Manager, string, string, string) {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	appData := filepath.Join(root, "appdata")
	localAppData := filepath.Join(root, "localappdata")
	_ = os.MkdirAll(home, 0o700)
	_ = os.MkdirAll(appData, 0o700)
	_ = os.MkdirAll(localAppData, 0o700)
	mgr := NewManager(Options{
		HomeDir:         home,
		AppDataDir:      appData,
		LocalAppDataDir: localAppData,
		BackupDir:       filepath.Join(appData, "ScnuJw", "backups", "agents"),
		ExePath:         exe,
		Getenv: func(key string) string {
			if env == nil {
				return ""
			}
			return env[key]
		},
	})
	return mgr, home, appData, localAppData
}

func newTestManager(t *testing.T, exe string) (*Manager, string, string) {
	t.Helper()
	mgr, home, appData, _ := newTestManagerWithEnv(t, exe, nil)
	return mgr, home, appData
}

func TestDetectImportIdempotentConflictAndUndo(t *testing.T) {
	exe := `C:\Program Files\ScnuJw\scnujw.exe`
	mgr, home, _ := newTestManager(t, `\\?\`+exe)

	// 1. All agents detected; manual-only flagged.
	all := mgr.DetectAll()
	var sawT3, sawCherry bool
	for _, a := range all {
		if a.ID == AgentT3Code {
			sawT3 = a.ManualOnly && a.State == StateManualOnly
		}
		if a.ID == AgentCherryStudio {
			sawCherry = a.ManualOnly && a.State == StateManualOnly
		}
	}
	if !sawT3 || !sawCherry {
		t.Fatal("expected T3 Code and Cherry Studio to be ManualOnly")
	}

	// 2. Claude Code JSON import preserving unrelated keys.
	claudePath := filepath.Join(home, ".claude.json")
	if err := os.WriteFile(claudePath, []byte(`{"theme":"dark","mcpServers":{"other":{"command":"node","args":["x.js"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := mgr.Import(AgentClaudeCode, false)
	if err != nil || !res.Changed || res.State != StateUpToDate || res.BackupPath == "" {
		t.Fatalf("unexpected import result: %+v err=%v", res, err)
	}

	// Verify normalized path (no \\?\ prefix) and preserved sibling server.
	raw, _ := os.ReadFile(claudePath)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("written claude json invalid: %v", err)
	}
	if doc["theme"] != "dark" {
		t.Fatalf("unrelated key lost: %s", raw)
	}
	servers := doc["mcpServers"].(map[string]any)
	if _, ok := servers["other"]; !ok {
		t.Fatalf("sibling mcpServer lost: %s", raw)
	}
	entry := servers[ServerEntryName].(map[string]any)
	if entry["type"] != "stdio" || entry["command"] != exe {
		t.Fatalf("unexpected claude entry: %+v", entry)
	}

	// 3. Second import is idempotent (no change, no extra backup).
	res2, err := mgr.Import(AgentClaudeCode, false)
	if err != nil || res2.Changed || res2.BackupPath != "" {
		t.Fatalf("expected idempotent no-op, got %+v err=%v", res2, err)
	}

	// 4. Conflict protection: different command is NOT overwritten when force=false.
	if err := os.WriteFile(claudePath, []byte(`{"mcpServers":{"scnujw-moodle":{"command":"C:\\other\\tool.exe","args":["foo"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	info, _ := mgr.Detect(AgentClaudeCode)
	if info.State != StateConflict {
		t.Fatalf("expected StateConflict, got %s", info.State)
	}
	if cRes, cErr := mgr.Import(AgentClaudeCode, false); cErr == nil || cRes.State != StateConflict || cRes.Changed {
		t.Fatalf("expected conflict refusal, got %+v err=%v", cRes, cErr)
	}
	// Force overwrite succeeds.
	if fRes, fErr := mgr.Import(AgentClaudeCode, true); fErr != nil || !fRes.Changed {
		t.Fatalf("expected forced overwrite success, got %+v err=%v", fRes, fErr)
	}

	// 5. Remove and single-key Undo preserves unrelated edit made between Remove and Undo.
	remRes, err := mgr.Remove(AgentClaudeCode, false)
	if err != nil || !remRes.Changed {
		t.Fatalf("remove failed: %+v err=%v", remRes, err)
	}
	// Simulate user adding another MCP server after Remove.
	rawAfterRem, _ := os.ReadFile(claudePath)
	var afterDoc map[string]any
	_ = json.Unmarshal(rawAfterRem, &afterDoc)
	afterDoc["userNote"] = "keep-me"
	patched, _ := json.MarshalIndent(afterDoc, "", "  ")
	_ = os.WriteFile(claudePath, patched, 0o600)

	if err := mgr.Undo(remRes.Snapshot); err != nil {
		t.Fatalf("undo failed: %v", err)
	}
	rawFinal, _ := os.ReadFile(claudePath)
	var finalDoc map[string]any
	_ = json.Unmarshal(rawFinal, &finalDoc)
	if finalDoc["userNote"] != "keep-me" {
		t.Fatalf("undo clobbered unrelated edit: %s", rawFinal)
	}
	if _, ok := finalDoc["mcpServers"].(map[string]any)[ServerEntryName]; !ok {
		t.Fatalf("undo did not restore removed entry: %s", rawFinal)
	}
}

func TestNeedsUpdateAndBackupRetention(t *testing.T) {
	oldExe := `D:\OldDir\scnujw.exe`
	newExe := `D:\NewDir\scnujw.exe`
	mgr, home, _ := newTestManager(t, newExe)

	cursorPath := filepath.Join(home, ".cursor", "mcp.json")
	_ = os.MkdirAll(filepath.Dir(cursorPath), 0o700)
	_ = os.WriteFile(cursorPath, []byte(`{"mcpServers":{"scnujw-moodle":{"command":"D:\\OldDir\\scnujw.exe","args":["mcp","moodle"]}}}`), 0o600)

	info, err := mgr.Detect(AgentCursor)
	if err != nil || info.State != StateNeedsUpdate || !info.NeedsUpdate || info.ExistingExe != oldExe {
		t.Fatalf("expected NeedsUpdate, got %+v err=%v", info, err)
	}
	if res, err := mgr.Import(AgentCursor, false); err != nil || !res.Changed {
		t.Fatalf("expected update on NeedsUpdate, got %+v err=%v", res, err)
	}

	// Backup retention cap: at most 10 backups kept.
	for i := 0; i < 15; i++ {
		if _, err := mgr.createBackup(AgentCursor, cursorPath, []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}
	bdir := filepath.Join(mgr.backupDir, string(AgentCursor))
	entries, err := os.ReadDir(bdir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) > maxBackupsPerFile {
		t.Fatalf("expected <= %d backups retained, got %d", maxBackupsPerFile, len(entries))
	}
}

func TestCodexMarkerBlockAndQuoteEscaping(t *testing.T) {
	exe := `C:\Program Files\ScnuJw\scnujw.exe`
	mgr, home, _ := newTestManager(t, exe)

	codexPath := filepath.Join(home, ".codex", "config.toml")
	_ = os.MkdirAll(filepath.Dir(codexPath), 0o700)
	original := "# user comment\nmodel = \"gpt-5\"\n\n[mcp_servers.other]\ncommand = 'node'\nargs = [\"a.js\"]\n"
	_ = os.WriteFile(codexPath, []byte(original), 0o600)

	res, err := mgr.Import(AgentCodex, false)
	if err != nil || !res.Changed {
		t.Fatalf("codex import failed: %+v err=%v", res, err)
	}
	after, _ := os.ReadFile(codexPath)
	s := string(after)
	if !strings.Contains(s, "# user comment") || !strings.Contains(s, "[mcp_servers.other]") {
		t.Fatalf("codex import damaged existing TOML:\n%s", s)
	}
	if !strings.Contains(s, "command = 'C:\\Program Files\\ScnuJw\\scnujw.exe'") {
		t.Fatalf("expected TOML single-quoted literal path:\n%s", s)
	}

	// Idempotent check.
	res2, err := mgr.Import(AgentCodex, false)
	if err != nil || res2.Changed {
		t.Fatalf("expected idempotent codex import, got %+v err=%v", res2, err)
	}

	// Path containing single quote falls back to double quotes.
	quoted := FormatTOMLString(`C:\O'Brien\scnujw.exe`)
	if !strings.HasPrefix(quoted, `"`) || !strings.Contains(quoted, `\\`) {
		t.Fatalf("expected double-quoted escaped path, got %s", quoted)
	}

	// Remove keeps unrelated TOML intact.
	rem, err := mgr.Remove(AgentCodex, false)
	if err != nil || !rem.Changed {
		t.Fatalf("codex remove failed: %+v err=%v", rem, err)
	}
	afterRem, _ := os.ReadFile(codexPath)
	if strings.Contains(string(afterRem), codexMarkerStart) || !strings.Contains(string(afterRem), "[mcp_servers.other]") {
		t.Fatalf("unexpected codex content after remove:\n%s", afterRem)
	}
}

func TestOpenCodeJSONCAndInvalidConfig(t *testing.T) {
	exe := `C:\ScnuJw\scnujw.exe`
	mgr, home, _ := newTestManager(t, exe)

	ocPath := filepath.Join(home, ".config", "opencode", "opencode.jsonc")
	_ = os.MkdirAll(filepath.Dir(ocPath), 0o700)
	jsonc := `{
  // line comment
  "provider": "https://api.example.com/v1", /* block comment */
  "mcp": {
    "existing": {
      "type": "local",
      "command": ["node", "server.js"],
      "enabled": true,
    },
  },
}
`
	_ = os.WriteFile(ocPath, []byte(jsonc), 0o600)

	res, err := mgr.Import(AgentOpenCode, false)
	if err != nil || !res.Changed {
		t.Fatalf("opencode import failed: %+v err=%v", res, err)
	}
	if res.Warning == "" {
		t.Fatal("expected warning when rewriting JSONC with comments")
	}

	raw, _ := os.ReadFile(ocPath)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("written opencode json invalid: %v\n%s", err, raw)
	}
	if doc["provider"] != "https://api.example.com/v1" {
		t.Fatalf("URL string corrupted by JSONC stripper: %s", raw)
	}
	mcpMap := doc["mcp"].(map[string]any)
	entry := mcpMap[ServerEntryName].(map[string]any)
	if entry["type"] != "local" || entry["enabled"] != true {
		t.Fatalf("unexpected opencode entry: %+v", entry)
	}

	// Verify invalid JSON is detected and never touched.
	geminiPath := filepath.Join(home, ".gemini", "settings.json")
	_ = os.MkdirAll(filepath.Dir(geminiPath), 0o700)
	_ = os.WriteFile(geminiPath, []byte("{broken"), 0o600)
	if info, _ := mgr.Detect(AgentGeminiCLI); info.State != StateConfigInvalid {
		t.Fatalf("expected StateConfigInvalid, got %s", info.State)
	}
	if _, err := mgr.Import(AgentGeminiCLI, true); err == nil {
		t.Fatal("expected import refusal on invalid JSON")
	}

	// Verify snippets.
	if !strings.Contains(GenericJSONSnippet(exe), ServerEntryName) {
		t.Fatal("GenericJSONSnippet missing entry name")
	}
	if !strings.Contains(GenericTOMLSnippet(exe), codexMarkerStart) {
		t.Fatal("GenericTOMLSnippet missing marker")
	}
}

func TestAllClientMetadataGroupsAndDetectedFlag(t *testing.T) {
	exe := `C:\ScnuJw\scnujw.exe`
	mgr, home, appData, _ := newTestManagerWithEnv(t, exe, nil)

	all := mgr.DetectAll()
	byID := make(map[AgentID]AgentInfo, len(all))
	for _, info := range all {
		byID[info.ID] = info
	}

	autoIDs := []AgentID{
		AgentTraeCN, AgentTrae, AgentQoder, AgentQoderCN,
		AgentWorkBuddy, AgentWorkBuddyAI, AgentCodeBuddy,
		AgentVSCode, AgentClaudeDesktop, AgentCursor,
		AgentClaudeCode, AgentCodex, AgentAntigravity,
		AgentGeminiCLI, AgentOpenCode, AgentWindsurf,
	}
	guidedIDs := []AgentID{
		AgentDoubaoWork, AgentCherryStudio, AgentT3Code,
	}

	if len(all) != len(autoIDs)+len(guidedIDs) {
		t.Fatalf("expected %d total agents, got %d", len(autoIDs)+len(guidedIDs), len(all))
	}

	for _, id := range autoIDs {
		info, ok := byID[id]
		if !ok {
			t.Fatalf("missing auto agent %s", id)
		}
		if info.Group != GroupAuto || info.ManualOnly {
			t.Fatalf("agent %s should be GroupAuto and non-manual, got group=%q manual=%v", id, info.Group, info.ManualOnly)
		}
		if info.Detected || info.State != StateNotInstalled {
			t.Fatalf("agent %s in empty env should be not_installed/undetected, got detected=%v state=%s", id, info.Detected, info.State)
		}
	}

	for _, id := range guidedIDs {
		info, ok := byID[id]
		if !ok {
			t.Fatalf("missing guided agent %s", id)
		}
		if info.Group != GroupGuided || !info.ManualOnly || info.State != StateManualOnly {
			t.Fatalf("agent %s should be GroupGuided + ManualOnly, got %+v", id, info)
		}
	}

	doubao := byID[AgentDoubaoWork]
	if doubao.Format != FormatSkillPack {
		t.Fatalf("expected Doubao Work format=%s, got %s", FormatSkillPack, doubao.Format)
	}
	if doubao.Detail != "豆包工作通过技能包或配置口令接入本地能力" {
		t.Fatalf("unexpected Doubao Work detail: %q", doubao.Detail)
	}
	if doubao.Snippet != DoubaoSetupPrompt(exe) {
		t.Fatalf("expected Doubao Work snippet to match DoubaoSetupPrompt")
	}

	// Product directory alone marks Detected=true + StateNotConfigured.
	if err := os.MkdirAll(filepath.Join(appData, "Trae CN"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".qoder"), 0o700); err != nil {
		t.Fatal(err)
	}
	traeInfo, err := mgr.Detect(AgentTraeCN)
	if err != nil || !traeInfo.Detected || traeInfo.State != StateNotConfigured {
		t.Fatalf("expected Trae CN detected/not_configured when product dir exists, got %+v err=%v", traeInfo, err)
	}
	qoderInfo, err := mgr.Detect(AgentQoder)
	if err != nil || !qoderInfo.Detected || qoderInfo.State != StateNotConfigured {
		t.Fatalf("expected Qoder detected/not_configured when product dir exists, got %+v err=%v", qoderInfo, err)
	}
}

func TestTraeCNAndTraeNoTypeFieldAndJSONC(t *testing.T) {
	exe := `C:\ScnuJw\scnujw.exe`
	mgr, _, appData, _ := newTestManagerWithEnv(t, exe, nil)

	cases := []struct {
		id  AgentID
		dir string
	}{
		{AgentTraeCN, filepath.Join(appData, "Trae CN", "User")},
		{AgentTrae, filepath.Join(appData, "Trae", "User")},
	}

	for _, tc := range cases {
		t.Run(string(tc.id), func(t *testing.T) {
			cfgPath := filepath.Join(tc.dir, "mcp.json")
			if err := os.MkdirAll(tc.dir, 0o700); err != nil {
				t.Fatal(err)
			}
			jsonc := `{
  // Trae MCP config
  "mcpServers": {
    "sibling": {
      "command": "npx",
      "args": ["-y", "demo"],
    },
  },
}
`
			if err := os.WriteFile(cfgPath, []byte(jsonc), 0o600); err != nil {
				t.Fatal(err)
			}

			info, err := mgr.Detect(tc.id)
			if err != nil || !info.Detected || info.State != StateNotConfigured || info.ConfigPath != cfgPath {
				t.Fatalf("unexpected detect for %s: %+v err=%v", tc.id, info, err)
			}
			// Verify snippet has NO "type" field.
			var snipDoc map[string]any
			if err := json.Unmarshal([]byte(info.Snippet), &snipDoc); err != nil {
				t.Fatalf("invalid snippet for %s: %v", tc.id, err)
			}
			snipEntry := snipDoc["mcpServers"].(map[string]any)[ServerEntryName].(map[string]any)
			if _, hasType := snipEntry["type"]; hasType {
				t.Fatalf("%s snippet must NOT include type field: %+v", tc.id, snipEntry)
			}

			res, err := mgr.Import(tc.id, false)
			if err != nil || !res.Changed || res.State != StateUpToDate || res.Warning == "" {
				t.Fatalf("unexpected import for %s: %+v err=%v", tc.id, res, err)
			}

			raw, err := os.ReadFile(cfgPath)
			if err != nil {
				t.Fatal(err)
			}
			var doc map[string]any
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatalf("written %s json invalid: %v\n%s", tc.id, err, raw)
			}
			servers := doc["mcpServers"].(map[string]any)
			if _, ok := servers["sibling"]; !ok {
				t.Fatalf("%s lost sibling server: %s", tc.id, raw)
			}
			entry := servers[ServerEntryName].(map[string]any)
			if _, hasType := entry["type"]; hasType {
				t.Fatalf("%s entry MUST NOT have a type field: %+v", tc.id, entry)
			}
			if entry["command"] != exe {
				t.Fatalf("%s wrong command: %+v", tc.id, entry)
			}

			// Idempotent re-import.
			if res2, err := mgr.Import(tc.id, false); err != nil || res2.Changed {
				t.Fatalf("expected idempotent import for %s, got %+v err=%v", tc.id, res2, err)
			}

			// Remove preserves sibling.
			rem, err := mgr.Remove(tc.id, false)
			if err != nil || !rem.Changed {
				t.Fatalf("remove failed for %s: %+v err=%v", tc.id, rem, err)
			}
			afterRem, _ := os.ReadFile(cfgPath)
			var remDoc map[string]any
			_ = json.Unmarshal(afterRem, &remDoc)
			remServers := remDoc["mcpServers"].(map[string]any)
			if _, ok := remServers["sibling"]; !ok {
				t.Fatalf("%s remove lost sibling: %s", tc.id, afterRem)
			}
			if _, ok := remServers[ServerEntryName]; ok {
				t.Fatalf("%s remove did not delete entry: %s", tc.id, afterRem)
			}
		})
	}
}

func TestQoderAndQoderCNSurgicalMergeAndEnvOverride(t *testing.T) {
	exe := `C:\ScnuJw\scnujw.exe`

	cases := []struct {
		id         AgentID
		envKey     string
		defaultDir string
	}{
		{AgentQoder, "QODER_CONFIG_DIR", ".qoder"},
		{AgentQoderCN, "QODERCN_CONFIG_DIR", ".qoder-cn"},
	}

	for _, tc := range cases {
		t.Run(string(tc.id), func(t *testing.T) {
			// 1. Default directory surgical merge.
			mgr, home, _, _ := newTestManagerWithEnv(t, exe, nil)
			cfgPath := filepath.Join(home, tc.defaultDir, "settings.json")
			if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
				t.Fatal(err)
			}
			orig := `{
  "providers": {
    "openai": {
      "baseUrl": "https://api.example.com/v1",
      "timeoutMs": 30000
    }
  },
  "model": "qoder-pro",
  "enabledPlugins": ["git-helper", "code-search"],
  "mcpServers": {
    "existing": {
      "command": "node",
      "args": ["tool.js"]
    }
  }
}`
			if err := os.WriteFile(cfgPath, []byte(orig), 0o600); err != nil {
				t.Fatal(err)
			}

			res, err := mgr.Import(tc.id, false)
			if err != nil || !res.Changed || res.State != StateUpToDate {
				t.Fatalf("%s import failed: %+v err=%v", tc.id, res, err)
			}

			raw, _ := os.ReadFile(cfgPath)
			var doc map[string]any
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatalf("%s invalid json: %v\n%s", tc.id, err, raw)
			}
			if doc["model"] != "qoder-pro" {
				t.Fatalf("%s lost model field: %s", tc.id, raw)
			}
			providers, ok := doc["providers"].(map[string]any)
			if !ok || providers["openai"].(map[string]any)["baseUrl"] != "https://api.example.com/v1" {
				t.Fatalf("%s lost providers field: %s", tc.id, raw)
			}
			plugins, ok := doc["enabledPlugins"].([]any)
			if !ok || len(plugins) != 2 || plugins[0] != "git-helper" || plugins[1] != "code-search" {
				t.Fatalf("%s lost enabledPlugins field: %s", tc.id, raw)
			}
			servers := doc["mcpServers"].(map[string]any)
			if _, ok := servers["existing"]; !ok {
				t.Fatalf("%s lost sibling mcpServer: %s", tc.id, raw)
			}
			entry := servers[ServerEntryName].(map[string]any)
			if entry["command"] != exe {
				t.Fatalf("%s wrong command: %+v", tc.id, entry)
			}
			if _, hasType := entry["type"]; hasType {
				t.Fatalf("%s should use standard entry without type: %+v", tc.id, entry)
			}

			// Remove & Undo keep providers/model/enabledPlugins untouched.
			rem, err := mgr.Remove(tc.id, false)
			if err != nil || !rem.Changed {
				t.Fatalf("%s remove failed: %+v err=%v", tc.id, rem, err)
			}
			if err := mgr.Undo(rem.Snapshot); err != nil {
				t.Fatalf("%s undo failed: %v", tc.id, err)
			}
			afterUndo, _ := os.ReadFile(cfgPath)
			var undoDoc map[string]any
			_ = json.Unmarshal(afterUndo, &undoDoc)
			if undoDoc["model"] != "qoder-pro" || undoDoc["providers"] == nil || undoDoc["enabledPlugins"] == nil {
				t.Fatalf("%s undo damaged top-level settings: %s", tc.id, afterUndo)
			}
			if _, ok := undoDoc["mcpServers"].(map[string]any)[ServerEntryName]; !ok {
				t.Fatalf("%s undo did not restore entry: %s", tc.id, afterUndo)
			}

			// 2. Environment variable override.
			customDir := filepath.Join(t.TempDir(), "custom-"+string(tc.id))
			if err := os.MkdirAll(customDir, 0o700); err != nil {
				t.Fatal(err)
			}
			mgrEnv, _, _, _ := newTestManagerWithEnv(t, exe, map[string]string{tc.envKey: customDir})
			envInfo, err := mgrEnv.Detect(tc.id)
			wantPath := filepath.Join(customDir, "settings.json")
			if err != nil || !envInfo.Detected || envInfo.ConfigPath != wantPath {
				t.Fatalf("%s env override failed: got %+v wantPath=%s err=%v", tc.id, envInfo, wantPath, err)
			}
		})
	}
}

func TestWorkBuddyAndWorkBuddyAIConnectorPreservationAndHint(t *testing.T) {
	exe := `C:\ScnuJw\scnujw.exe`

	cases := []struct {
		id         AgentID
		envKey     string
		defaultDir string
		wantHint   string
	}{
		{AgentWorkBuddy, "WORKBUDDY_CONFIG_DIR", ".workbuddy", "WorkBuddy"},
		{AgentWorkBuddyAI, "WORKBUDDY_AI_CONFIG_DIR", ".workbuddy-ai", "WorkBuddy AI"},
	}

	for _, tc := range cases {
		t.Run(string(tc.id), func(t *testing.T) {
			mgr, home, _, _ := newTestManagerWithEnv(t, exe, nil)
			cfgPath := filepath.Join(home, tc.defaultDir, "mcp.json")
			if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
				t.Fatal(err)
			}
			orig := `{
  "mcpServers": {
    "corp-connector": {
      "managedBy": "connector",
      "url": "https://connector.internal/mcp",
      "enabled": true
    },
    "local-tool": {
      "command": "npx",
      "args": ["-y", "local-tool"]
    }
  }
}`
			if err := os.WriteFile(cfgPath, []byte(orig), 0o600); err != nil {
				t.Fatal(err)
			}

			info, err := mgr.Detect(tc.id)
			if err != nil || !info.Detected || info.State != StateNotConfigured {
				t.Fatalf("%s detect failed: %+v err=%v", tc.id, info, err)
			}
			if !strings.Contains(info.PostImportHint, tc.wantHint) || !strings.Contains(info.PostImportHint, ServerEntryName) {
				t.Fatalf("%s unexpected PostImportHint: %q", tc.id, info.PostImportHint)
			}

			res, err := mgr.Import(tc.id, false)
			if err != nil || !res.Changed || res.State != StateUpToDate {
				t.Fatalf("%s import failed: %+v err=%v", tc.id, res, err)
			}

			raw, _ := os.ReadFile(cfgPath)
			var doc map[string]any
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatalf("%s invalid json: %v\n%s", tc.id, err, raw)
			}
			servers := doc["mcpServers"].(map[string]any)
			conn, ok := servers["corp-connector"].(map[string]any)
			if !ok || conn["managedBy"] != "connector" || conn["url"] != "https://connector.internal/mcp" {
				t.Fatalf("%s damaged managedBy:connector entry: %s", tc.id, raw)
			}
			if _, ok := servers["local-tool"]; !ok {
				t.Fatalf("%s lost sibling local-tool: %s", tc.id, raw)
			}
			if servers[ServerEntryName].(map[string]any)["command"] != exe {
				t.Fatalf("%s wrong imported command: %s", tc.id, raw)
			}

			// Remove must preserve managedBy:"connector" entry.
			rem, err := mgr.Remove(tc.id, false)
			if err != nil || !rem.Changed {
				t.Fatalf("%s remove failed: %+v err=%v", tc.id, rem, err)
			}
			afterRem, _ := os.ReadFile(cfgPath)
			var remDoc map[string]any
			_ = json.Unmarshal(afterRem, &remDoc)
			remServers := remDoc["mcpServers"].(map[string]any)
			connAfter, ok := remServers["corp-connector"].(map[string]any)
			if !ok || connAfter["managedBy"] != "connector" {
				t.Fatalf("%s remove damaged managedBy:connector entry: %s", tc.id, afterRem)
			}
			if _, ok := remServers[ServerEntryName]; ok {
				t.Fatalf("%s remove did not delete scnujw-moodle: %s", tc.id, afterRem)
			}

			// Env override check.
			customDir := filepath.Join(t.TempDir(), "wb-"+string(tc.id))
			_ = os.MkdirAll(customDir, 0o700)
			mgrEnv, _, _, _ := newTestManagerWithEnv(t, exe, map[string]string{tc.envKey: customDir})
			envInfo, err := mgrEnv.Detect(tc.id)
			wantPath := filepath.Join(customDir, "mcp.json")
			if err != nil || !envInfo.Detected || envInfo.ConfigPath != wantPath {
				t.Fatalf("%s env override failed: got %+v wantPath=%s err=%v", tc.id, envInfo, wantPath, err)
			}
		})
	}
}

func TestCodeBuddyCodeProbeOrderAndEnvOverride(t *testing.T) {
	exe := `C:\ScnuJw\scnujw.exe`
	mgr, home, _, _ := newTestManagerWithEnv(t, exe, nil)

	cbDir := filepath.Join(home, ".codebuddy")
	dotMCP := filepath.Join(cbDir, ".mcp.json")
	plainMCP := filepath.Join(cbDir, "mcp.json")
	homeJSON := filepath.Join(home, ".codebuddy.json")

	// 1. Nothing exists -> default path is ~/.codebuddy.json, Detected=false.
	info, err := mgr.Detect(AgentCodeBuddy)
	if err != nil || info.Detected || info.ConfigPath != homeJSON {
		t.Fatalf("expected default ~/.codebuddy.json when absent, got %+v err=%v", info, err)
	}

	// 2. ~/.codebuddy directory exists without files -> default path is ~/.codebuddy/.mcp.json, Detected=true.
	if err := os.MkdirAll(cbDir, 0o700); err != nil {
		t.Fatal(err)
	}
	info, err = mgr.Detect(AgentCodeBuddy)
	if err != nil || !info.Detected || info.State != StateNotConfigured || info.ConfigPath != dotMCP {
		t.Fatalf("expected ~/.codebuddy/.mcp.json when dir exists, got %+v err=%v", info, err)
	}

	// 3. Probe order: ~/.codebuddy.json (3rd) < ~/.codebuddy/mcp.json (2nd) < ~/.codebuddy/.mcp.json (1st).
	if err := os.WriteFile(homeJSON, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if info, _ = mgr.Detect(AgentCodeBuddy); info.ConfigPath != homeJSON {
		t.Fatalf("expected probe to pick %s, got %s", homeJSON, info.ConfigPath)
	}

	if err := os.WriteFile(plainMCP, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if info, _ = mgr.Detect(AgentCodeBuddy); info.ConfigPath != plainMCP {
		t.Fatalf("expected probe to prefer %s over %s, got %s", plainMCP, homeJSON, info.ConfigPath)
	}

	if err := os.WriteFile(dotMCP, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if info, _ = mgr.Detect(AgentCodeBuddy); info.ConfigPath != dotMCP {
		t.Fatalf("expected probe to prefer %s over %s, got %s", dotMCP, plainMCP, info.ConfigPath)
	}

	// Import writes to highest-priority .mcp.json.
	res, err := mgr.Import(AgentCodeBuddy, false)
	if err != nil || !res.Changed || res.State != StateUpToDate {
		t.Fatalf("codebuddy import failed: %+v err=%v", res, err)
	}
	raw, _ := os.ReadFile(dotMCP)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("invalid codebuddy json: %v", err)
	}
	if doc["mcpServers"].(map[string]any)[ServerEntryName].(map[string]any)["command"] != exe {
		t.Fatalf("unexpected codebuddy entry: %s", raw)
	}

	// 4. CODEBUDDY_CONFIG_DIR override defaults to <override>/.mcp.json.
	customDir := filepath.Join(t.TempDir(), "custom-codebuddy")
	_ = os.MkdirAll(customDir, 0o700)
	mgrEnv, _, _, _ := newTestManagerWithEnv(t, exe, map[string]string{"CODEBUDDY_CONFIG_DIR": customDir})
	envInfo, err := mgrEnv.Detect(AgentCodeBuddy)
	wantPath := filepath.Join(customDir, ".mcp.json")
	if err != nil || !envInfo.Detected || envInfo.ConfigPath != wantPath {
		t.Fatalf("CODEBUDDY_CONFIG_DIR override failed: got %+v wantPath=%s err=%v", envInfo, wantPath, err)
	}
}

func TestVSCodeServersRootAndStdioType(t *testing.T) {
	exe := `C:\ScnuJw\scnujw.exe`
	mgr, _, appData, _ := newTestManagerWithEnv(t, exe, nil)

	cfgPath := filepath.Join(appData, "Code", "User", "mcp.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		t.Fatal(err)
	}
	jsonc := `{
  // VS Code MCP servers
  "inputs": [],
  "servers": {
    "github": {
      "type": "stdio",
      "command": "npx",
      "args": ["-y", "@modelcontextprotocol/server-github"],
    },
  },
}
`
	if err := os.WriteFile(cfgPath, []byte(jsonc), 0o600); err != nil {
		t.Fatal(err)
	}

	info, err := mgr.Detect(AgentVSCode)
	if err != nil || !info.Detected || info.State != StateNotConfigured || info.ConfigPath != cfgPath {
		t.Fatalf("vscode detect failed: %+v err=%v", info, err)
	}
	// Verify snippet uses "servers" root + "type":"stdio".
	var snip map[string]any
	if err := json.Unmarshal([]byte(info.Snippet), &snip); err != nil {
		t.Fatalf("invalid vscode snippet: %v", err)
	}
	if _, hasMCPServers := snip["mcpServers"]; hasMCPServers {
		t.Fatalf("vscode snippet must use servers root, not mcpServers: %s", info.Snippet)
	}
	snipEntry := snip["servers"].(map[string]any)[ServerEntryName].(map[string]any)
	if snipEntry["type"] != "stdio" {
		t.Fatalf("vscode snippet must have type=stdio: %+v", snipEntry)
	}

	res, err := mgr.Import(AgentVSCode, false)
	if err != nil || !res.Changed || res.State != StateUpToDate || res.Warning == "" {
		t.Fatalf("vscode import failed: %+v err=%v", res, err)
	}

	raw, _ := os.ReadFile(cfgPath)
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("invalid written vscode json: %v\n%s", err, raw)
	}
	if _, hasWrongRoot := doc["mcpServers"]; hasWrongRoot {
		t.Fatalf("vscode must write under servers, not mcpServers: %s", raw)
	}
	if doc["inputs"] == nil {
		t.Fatalf("vscode lost inputs key: %s", raw)
	}
	servers := doc["servers"].(map[string]any)
	if _, ok := servers["github"]; !ok {
		t.Fatalf("vscode lost sibling server: %s", raw)
	}
	entry := servers[ServerEntryName].(map[string]any)
	if entry["type"] != "stdio" || entry["command"] != exe {
		t.Fatalf("vscode entry missing type:stdio or command: %+v", entry)
	}

	// Remove & Undo operate cleanly on "servers" container.
	rem, err := mgr.Remove(AgentVSCode, false)
	if err != nil || !rem.Changed {
		t.Fatalf("vscode remove failed: %+v err=%v", rem, err)
	}
	if err := mgr.Undo(rem.Snapshot); err != nil {
		t.Fatalf("vscode undo failed: %v", err)
	}
	afterUndo, _ := os.ReadFile(cfgPath)
	var undoDoc map[string]any
	_ = json.Unmarshal(afterUndo, &undoDoc)
	if _, ok := undoDoc["servers"].(map[string]any)[ServerEntryName]; !ok {
		t.Fatalf("vscode undo did not restore entry under servers: %s", afterUndo)
	}
}

func TestClaudeDesktopStandardAndMSIX(t *testing.T) {
	exe := `C:\ScnuJw\scnujw.exe`

	// Case A: MSIX package directory exists without standard %APPDATA%\Claude.
	mgr, _, appData, localAppData := newTestManagerWithEnv(t, exe, nil)
	msixClaudeDir := filepath.Join(localAppData, "Packages", "Claude_pzs8sxrjxfjjc", "LocalCache", "Roaming", "Claude")
	msixCfgPath := filepath.Join(msixClaudeDir, "claude_desktop_config.json")
	if err := os.MkdirAll(msixClaudeDir, 0o700); err != nil {
		t.Fatal(err)
	}

	info, err := mgr.Detect(AgentClaudeDesktop)
	if err != nil || !info.Detected || info.State != StateNotConfigured || info.ConfigPath != msixCfgPath {
		t.Fatalf("expected MSIX claude desktop detection at %s, got %+v err=%v", msixCfgPath, info, err)
	}

	res, err := mgr.Import(AgentClaudeDesktop, false)
	if err != nil || !res.Changed || res.State != StateUpToDate {
		t.Fatalf("MSIX claude desktop import failed: %+v err=%v", res, err)
	}
	if _, err := os.Stat(msixCfgPath); err != nil {
		t.Fatalf("expected MSIX config file created at %s: %v", msixCfgPath, err)
	}
	infoAfter, err := mgr.Detect(AgentClaudeDesktop)
	if err != nil || infoAfter.State != StateUpToDate || infoAfter.ConfigPath != msixCfgPath {
		t.Fatalf("expected MSIX StateUpToDate, got %+v err=%v", infoAfter, err)
	}

	// Case B: Standard %APPDATA%\Claude\claude_desktop_config.json takes precedence when present.
	stdCfgPath := filepath.Join(appData, "Claude", "claude_desktop_config.json")
	if err := os.MkdirAll(filepath.Dir(stdCfgPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stdCfgPath, []byte(`{"mcpServers":{"std-other":{"command":"node","args":["a.js"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	infoStd, err := mgr.Detect(AgentClaudeDesktop)
	if err != nil || !infoStd.Detected || infoStd.ConfigPath != stdCfgPath || infoStd.State != StateNotConfigured {
		t.Fatalf("expected standard path %s to win over MSIX, got %+v err=%v", stdCfgPath, infoStd, err)
	}
	if resStd, err := mgr.Import(AgentClaudeDesktop, false); err != nil || !resStd.Changed {
		t.Fatalf("standard claude desktop import failed: %+v err=%v", resStd, err)
	}
	stdRaw, _ := os.ReadFile(stdCfgPath)
	var stdDoc map[string]any
	_ = json.Unmarshal(stdRaw, &stdDoc)
	stdServers := stdDoc["mcpServers"].(map[string]any)
	if _, ok := stdServers["std-other"]; !ok {
		t.Fatalf("standard claude desktop lost sibling: %s", stdRaw)
	}
	if stdServers[ServerEntryName].(map[string]any)["command"] != exe {
		t.Fatalf("standard claude desktop wrong entry: %s", stdRaw)
	}
}

func TestAntigravityPrimaryPathAndLegacyFallback(t *testing.T) {
	exe := `C:\ScnuJw\scnujw.exe`
	mgr, home, _, _ := newTestManagerWithEnv(t, exe, nil)

	primaryPath := filepath.Join(home, ".gemini", "config", "mcp_config.json")
	legacyPath := filepath.Join(home, ".gemini", "antigravity", "mcp_config.json")

	// 1. Neither exists -> defaults to primary ~/.gemini/config/mcp_config.json.
	info, err := mgr.Detect(AgentAntigravity)
	if err != nil || info.Detected || info.ConfigPath != primaryPath {
		t.Fatalf("expected default primary path %s, got %+v err=%v", primaryPath, info, err)
	}

	// 2. Legacy file exists, primary does not -> falls back to legacy path.
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacyPath, []byte(`{"mcpServers":{"legacy-tool":{"command":"node","args":["x.js"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	infoLegacy, err := mgr.Detect(AgentAntigravity)
	if err != nil || !infoLegacy.Detected || infoLegacy.ConfigPath != legacyPath || infoLegacy.State != StateNotConfigured {
		t.Fatalf("expected legacy fallback %s, got %+v err=%v", legacyPath, infoLegacy, err)
	}
	if res, err := mgr.Import(AgentAntigravity, false); err != nil || !res.Changed {
		t.Fatalf("legacy antigravity import failed: %+v err=%v", res, err)
	}

	// 3. Primary file exists alongside legacy -> primary ~/.gemini/config/mcp_config.json ALWAYS wins.
	if err := os.MkdirAll(filepath.Dir(primaryPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(primaryPath, []byte(`{"mcpServers":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	infoPrimary, err := mgr.Detect(AgentAntigravity)
	if err != nil || !infoPrimary.Detected || infoPrimary.ConfigPath != primaryPath || infoPrimary.State != StateNotConfigured {
		t.Fatalf("expected primary path %s to take precedence over legacy, got %+v err=%v", primaryPath, infoPrimary, err)
	}
	resPrimary, err := mgr.Import(AgentAntigravity, false)
	if err != nil || !resPrimary.Changed || resPrimary.State != StateUpToDate {
		t.Fatalf("primary antigravity import failed: %+v err=%v", resPrimary, err)
	}
	raw, _ := os.ReadFile(primaryPath)
	var doc map[string]any
	_ = json.Unmarshal(raw, &doc)
	if doc["mcpServers"].(map[string]any)[ServerEntryName].(map[string]any)["command"] != exe {
		t.Fatalf("unexpected primary antigravity entry: %s", raw)
	}
}
