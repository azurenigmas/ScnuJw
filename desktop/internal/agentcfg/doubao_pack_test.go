package agentcfg

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportDoubaoSkillPackFolderAndZip(t *testing.T) {
	baseDir := t.TempDir()
	rawExe := `\\?\C:\Program Files\ScnuJw\scnujw.exe`
	wantExe := `C:\Program Files\ScnuJw\scnujw.exe`

	folderPath, zipPath, err := ExportDoubaoSkillPack(baseDir, rawExe)
	if err != nil {
		t.Fatalf("ExportDoubaoSkillPack failed: %v", err)
	}

	if filepath.Base(folderPath) != "scnujw-moodle-doubao-skill" {
		t.Fatalf("unexpected folder basename: %s", folderPath)
	}
	if filepath.Base(zipPath) != "scnujw-moodle-doubao-skill.zip" {
		t.Fatalf("unexpected zip basename: %s", zipPath)
	}
	if filepath.Dir(folderPath) != filepath.Dir(zipPath) {
		t.Fatalf("folder %s and zip %s must be siblings", folderPath, zipPath)
	}

	// Verify BOTH folder and sibling ZIP exist on disk.
	folderInfo, err := os.Stat(folderPath)
	if err != nil || !folderInfo.IsDir() {
		t.Fatalf("expected skill-pack folder at %s, err=%v", folderPath, err)
	}
	zipInfo, err := os.Stat(zipPath)
	if err != nil || zipInfo.IsDir() || zipInfo.Size() == 0 {
		t.Fatalf("expected non-empty sibling zip at %s, err=%v", zipPath, err)
	}

	// Verify folder plugin.json.
	pluginJSONPath := filepath.Join(folderPath, "plugin.json")
	pluginRaw, err := os.ReadFile(pluginJSONPath)
	if err != nil {
		t.Fatalf("read plugin.json: %v", err)
	}
	var manifest doubaoPluginManifest
	if err := json.Unmarshal(pluginRaw, &manifest); err != nil {
		t.Fatalf("invalid plugin.json: %v\n%s", err, pluginRaw)
	}
	if manifest.Name != ServerEntryName || manifest.Version == "" {
		t.Fatalf("unexpected manifest identity: %+v", manifest)
	}
	if len(manifest.Skills) != 1 || manifest.Skills[0] != "./skills/scnujw-moodle/SKILL.md" {
		t.Fatalf("unexpected manifest skills: %+v", manifest.Skills)
	}
	srvEntry, ok := manifest.MCPServers[ServerEntryName]
	if !ok {
		t.Fatalf("missing %s in manifest mcpServers: %+v", ServerEntryName, manifest.MCPServers)
	}
	if srvEntry["command"] != wantExe {
		t.Fatalf("expected normalized command %q, got %v", wantExe, srvEntry["command"])
	}
	argsAny, ok := srvEntry["args"].([]any)
	if !ok || len(argsAny) != 2 || argsAny[0] != "mcp" || argsAny[1] != "moodle" {
		t.Fatalf("unexpected manifest args: %+v", srvEntry["args"])
	}

	// Verify folder SKILL.md.
	skillMDPath := filepath.Join(folderPath, "skills", "scnujw-moodle", "SKILL.md")
	skillRaw, err := os.ReadFile(skillMDPath)
	if err != nil {
		t.Fatalf("read SKILL.md: %v", err)
	}
	skillText := string(skillRaw)
	for _, want := range []string{ServerEntryName, wantExe, "moodle_site_info", "dry_run=true", "confirm_token"} {
		if !strings.Contains(skillText, want) {
			t.Fatalf("SKILL.md missing %q", want)
		}
	}

	// Verify ZIP archive contains exact same files byte-for-byte.
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open zip %s: %v", zipPath, err)
	}
	zipContents := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			zr.Close()
			t.Fatalf("open zip entry %s: %v", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			zr.Close()
			t.Fatalf("read zip entry %s: %v", f.Name, err)
		}
		zipContents[f.Name] = data
	}
	_ = zr.Close()

	if len(zipContents) != 2 {
		t.Fatalf("expected 2 files in zip, got %d", len(zipContents))
	}
	if !bytes.Equal(zipContents["plugin.json"], pluginRaw) {
		t.Fatal("zip plugin.json differs from folder plugin.json")
	}
	if !bytes.Equal(zipContents["skills/scnujw-moodle/SKILL.md"], skillRaw) {
		t.Fatal("zip SKILL.md differs from folder SKILL.md")
	}

	// Re-exporting with a new executable path overwrites both folder and ZIP cleanly.
	updatedExe := `D:\ScnuJw\scnujw.exe`
	folderPath2, zipPath2, err := ExportDoubaoSkillPack(baseDir, updatedExe)
	if err != nil {
		t.Fatalf("re-export failed: %v", err)
	}
	if folderPath2 != folderPath || zipPath2 != zipPath {
		t.Fatalf("unexpected paths on re-export: folder=%s zip=%s", folderPath2, zipPath2)
	}
	updatedRaw, err := os.ReadFile(pluginJSONPath)
	if err != nil || !strings.Contains(string(updatedRaw), `D:\\ScnuJw\\scnujw.exe`) {
		t.Fatalf("re-exported plugin.json did not update exe path: err=%v\n%s", err, updatedRaw)
	}
}

func TestExportDoubaoSkillPackValidation(t *testing.T) {
	if _, _, err := ExportDoubaoSkillPack("", `C:\ScnuJw\scnujw.exe`); err == nil {
		t.Fatal("expected error when baseDir is empty")
	}
	if _, _, err := ExportDoubaoSkillPack(t.TempDir(), "   "); err == nil {
		t.Fatal("expected error when exePath is empty")
	}
}

func TestDoubaoSetupPrompt(t *testing.T) {
	prompt := DoubaoSetupPrompt(`\\?\D:\Tools\ScnuJw\scnujw.exe`)
	for _, want := range []string{
		ServerEntryName,
		"stdio",
		`D:\Tools\ScnuJw\scnujw.exe`,
		`["mcp", "moodle"]`,
		"moodle_site_info",
		"moodle_upcoming(days=7)",
		"dry_run=true",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("DoubaoSetupPrompt missing %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, `\\?\`) {
		t.Fatalf("DoubaoSetupPrompt leaked extended path prefix:\n%s", prompt)
	}
}
