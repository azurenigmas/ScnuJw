package agentcfg

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const doubaoPackDirName = "scnujw-moodle-doubao-skill"

type doubaoPluginManifest struct {
	Name        string                    `json:"name"`
	DisplayName string                    `json:"displayName"`
	Version     string                    `json:"version"`
	Description string                    `json:"description"`
	Skills      []string                  `json:"skills"`
	MCPServers  map[string]map[string]any `json:"mcpServers"`
}

// ExportDoubaoSkillPack writes BOTH an openable skill-pack folder
// (<baseDir>/scnujw-moodle-doubao-skill/) and a sibling ZIP archive
// (<baseDir>/scnujw-moodle-doubao-skill.zip) for Doubao Work (豆包工作).
func ExportDoubaoSkillPack(baseDir, exePath string) (folderPath, zipPath string, err error) {
	baseDir = strings.TrimSpace(baseDir)
	if baseDir == "" {
		return "", "", errors.New("export base directory is required")
	}
	exe := NormalizeExePath(exePath)
	if exe == "" {
		return "", "", errors.New("scnujw executable path is required")
	}

	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", "", fmt.Errorf("resolve export directory: %w", err)
	}
	folderPath = filepath.Join(absBase, doubaoPackDirName)
	zipPath = filepath.Join(absBase, doubaoPackDirName+".zip")

	pluginJSON, err := buildDoubaoPluginJSON(exe)
	if err != nil {
		return "", "", fmt.Errorf("encode plugin.json: %w", err)
	}
	skillMD := []byte(buildDoubaoSkillMarkdown(exe))

	files := []struct {
		relPath string
		data    []byte
	}{
		{relPath: "plugin.json", data: pluginJSON},
		{relPath: "skills/scnujw-moodle/SKILL.md", data: skillMD},
	}

	for _, f := range files {
		dest := filepath.Join(folderPath, filepath.FromSlash(f.relPath))
		if err := atomicWriteFile(dest, f.data, 0o600); err != nil {
			return "", "", fmt.Errorf("write %s: %w", f.relPath, err)
		}
	}

	if err := writeDoubaoZip(zipPath, files); err != nil {
		return "", "", fmt.Errorf("write skill zip: %w", err)
	}

	return folderPath, zipPath, nil
}

// DoubaoSetupPrompt returns a concise copy-ready Chinese setup prompt users can paste
// straight into 豆包工作 to configure the local scnujw-moodle MCP tool.
func DoubaoSetupPrompt(exePath string) string {
	exe := NormalizeExePath(exePath)
	return strings.Join([]string{
		"请为我接入本地 MCP 工具 scnujw-moodle（华南师范大学砺儒云学习助手）：",
		"- 传输方式：stdio",
		fmt.Sprintf("- 启动命令：%s", exe),
		`- 启动参数：["mcp", "moodle"]`,
		"接入完成后，请先调用 moodle_site_info 和 moodle_upcoming(days=7) 验证连通性，并汇报当前账号状态与未来 7 天待办事项。",
		"注意：默认优先只读查询；涉及正式提交作业、撤回提交、发送消息或论坛发帖前，必须先执行 dry_run=true 给我确认。",
	}, "\n")
}

func buildDoubaoPluginJSON(exe string) ([]byte, error) {
	manifest := doubaoPluginManifest{
		Name:        ServerEntryName,
		DisplayName: "ScnuJw 砺儒云助手",
		Version:     "1.0.0",
		Description: "通过本地 ScnuJw MCP 服务查询华南师范大学砺儒云课程、课件、作业、测验、公告与受控提交。",
		Skills:      []string{"./skills/scnujw-moodle/SKILL.md"},
		MCPServers: map[string]map[string]any{
			ServerEntryName: {
				"command": exe,
				"args":    []string{"mcp", "moodle"},
			},
		},
	}
	b, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func buildDoubaoSkillMarkdown(exe string) string {
	return strings.Join([]string{
		"---",
		"name: scnujw-moodle",
		"description: 通过本地 ScnuJw 砺儒云 MCP 服务查询课程、课件、作业 DDL、测验状态、公告与站内消息，并在用户确认下安全处理草稿与提交。",
		"---",
		"",
		"# ScnuJw 砺儒云本地能力指南",
		"",
		"## 连接方式",
		"",
		"- MCP 服务名：`scnujw-moodle`",
		"- 传输协议：本地 `stdio`",
		fmt.Sprintf("- 启动命令：`%s`", exe),
		"- 启动参数：`[\"mcp\", \"moodle\"]`",
		"",
		"## 常用工具",
		"",
		"1. 状态与课程：`moodle_site_info`、`moodle_list_courses`、`moodle_course_contents`、`moodle_download_file`",
		"2. 作业与成绩：`moodle_assignments`、`moodle_assignment_detail`、`moodle_grades`",
		"3. 测验与日程：`moodle_quizzes`、`moodle_quiz_attempts`、`moodle_upcoming`、`moodle_calendar_events`",
		"4. 公告与沟通：`moodle_announcements`、`moodle_forum_discussions`、`moodle_forum_posts`、`moodle_messages`",
		"5. 受控写入（需用户在 ScnuJw 开启可写模式）：`moodle_draft_upload`、`moodle_assignment_save_submission`、`moodle_assignment_submit`、`moodle_assignment_remove_submission`、`moodle_message_send`、`moodle_forum_reply`、`moodle_mark_read`",
		"",
		"## 安全与使用约束",
		"",
		"- 读操作优先：回答课程、作业、公告、成绩问题前先调用对应只读工具，不臆造数据。",
		"- 写操作先确认：调用 `moodle_assignment_submit`、`moodle_assignment_remove_submission`、`moodle_message_send`、`moodle_forum_reply` 时，先执行 `dry_run=true` 展示计划，待用户明确同意后再携带一次性 `confirm_token` 执行。",
		"- 测验仅只读：只查询测验时间和作答记录，不提供自动作答能力。",
		"- 边界透明：本能力仅覆盖砺儒云（Moodle），不包含教务系统课表与考试座位工具。",
		"- 隐私保护：不要在回复中输出本地密钥、令牌或账号密码。",
		"",
	}, "\n")
}

func writeDoubaoZip(zipPath string, files []struct {
	relPath string
	data    []byte
}) error {
	dir := filepath.Dir(zipPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".scnujw-zip-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	zw := zip.NewWriter(tmp)
	for _, f := range files {
		hdr := &zip.FileHeader{
			Name:   f.relPath,
			Method: zip.Deflate,
		}
		hdr.SetMode(0o644)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			_ = zw.Close()
			_ = tmp.Close()
			return err
		}
		if _, err := w.Write(f.data); err != nil {
			_ = zw.Close()
			_ = tmp.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, zipPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}
