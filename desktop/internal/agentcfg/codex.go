package agentcfg

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	codexMarkerStart = "# >>> scnujw-moodle (managed by ScnuJw) >>>"
	codexMarkerEnd   = "# <<< scnujw-moodle <<<"
)

var (
	codexCmdLineRe  = regexp.MustCompile(`(?m)^\s*command\s*=\s*(.+?)\s*$`)
	codexArgsLineRe = regexp.MustCompile(`(?m)^\s*args\s*=\s*\[(.*?)\]\s*$`)
	codexHeaderRe   = regexp.MustCompile(`(?m)^\s*\[mcp_servers\.scnujw-moodle\]\s*$`)
	nextSectionRe   = regexp.MustCompile(`(?m)^\s*\[[^\]]+\]\s*$`)
)

// FormatTOMLString encodes a Windows/POSIX path using TOML literal single quotes when possible,
// falling back to double quotes with escaping if the path contains a single quote.
func FormatTOMLString(s string) string {
	if !strings.ContainsRune(s, '\'') && !strings.ContainsAny(s, "\r\n") {
		return "'" + s + "'"
	}
	esc := strings.ReplaceAll(s, `\`, `\\`)
	esc = strings.ReplaceAll(esc, `"`, `\"`)
	esc = strings.ReplaceAll(esc, "\r", `\r`)
	esc = strings.ReplaceAll(esc, "\n", `\n`)
	return `"` + esc + `"`
}

// GenericTOMLSnippet returns the copy-ready TOML marker block for Codex.
func GenericTOMLSnippet(exePath string) string {
	exe := NormalizeExePath(exePath)
	return strings.Join([]string{
		codexMarkerStart,
		"[mcp_servers." + ServerEntryName + "]",
		"command = " + FormatTOMLString(exe),
		`args = ["mcp", "moodle"]`,
		codexMarkerEnd,
	}, "\n")
}

// findCodexBlock locates either the managed marker block or an unmanaged [mcp_servers.scnujw-moodle] section.
// Returns (startIdx, endIdx, blockText, managed, found).
func findCodexBlock(content string) (int, int, string, bool, bool) {
	if sIdx := strings.Index(content, codexMarkerStart); sIdx >= 0 {
		if eRel := strings.Index(content[sIdx:], codexMarkerEnd); eRel >= 0 {
			eIdx := sIdx + eRel + len(codexMarkerEnd)
			// Include trailing newline if present.
			if eIdx < len(content) && content[eIdx] == '\r' {
				eIdx++
			}
			if eIdx < len(content) && content[eIdx] == '\n' {
				eIdx++
			}
			return sIdx, eIdx, content[sIdx:eIdx], true, true
		}
	}

	loc := codexHeaderRe.FindStringIndex(content)
	if loc == nil {
		return 0, 0, "", false, false
	}
	start := loc[0]
	rest := content[loc[1]:]
	end := len(content)
	if next := nextSectionRe.FindStringIndex(rest); next != nil {
		end = loc[1] + next[0]
	}
	return start, end, content[start:end], false, true
}

// parseCodexBlock extracts command and args from a TOML block.
func parseCodexBlock(block string) (cmd string, args []string, ok bool) {
	cm := codexCmdLineRe.FindStringSubmatch(block)
	if len(cm) >= 2 {
		c, parsedOK := parseTOMLString(cm[1])
		if !parsedOK {
			return "", nil, false
		}
		cmd = c
	}
	am := codexArgsLineRe.FindStringSubmatch(block)
	if len(am) >= 2 {
		args = parseTOMLStringArray(am[1])
	}
	return cmd, args, cmd != ""
}

func parseTOMLString(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return s[1 : len(s)-1], true
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		inner := s[1 : len(s)-1]
		inner = strings.ReplaceAll(inner, `\"`, `"`)
		inner = strings.ReplaceAll(inner, `\\`, `\`)
		inner = strings.ReplaceAll(inner, `\r`, "\r")
		inner = strings.ReplaceAll(inner, `\n`, "\n")
		return inner, true
	}
	return "", false
}

func parseTOMLStringArray(inner string) []string {
	var out []string
	parts := strings.Split(inner, ",")
	for _, p := range parts {
		if v, ok := parseTOMLString(p); ok {
			out = append(out, v)
		}
	}
	return out
}

func upsertCodexBlock(content, block string) string {
	blockWithNL := strings.TrimRight(block, "\r\n") + "\n"
	if s, e, _, _, found := findCodexBlock(content); found {
		return content[:s] + blockWithNL + content[e:]
	}
	if strings.TrimSpace(content) == "" {
		return blockWithNL
	}
	sep := "\n\n"
	if strings.HasSuffix(content, "\n\n") || strings.HasSuffix(content, "\r\n\r\n") {
		sep = ""
	} else if strings.HasSuffix(content, "\n") {
		sep = "\n"
	}
	return content + sep + blockWithNL
}

func removeCodexBlock(content string) (string, string, bool) {
	s, e, prev, _, found := findCodexBlock(content)
	if !found {
		return content, "", false
	}
	before := strings.TrimRight(content[:s], " \t")
	after := content[e:]
	var updated string
	switch {
	case strings.TrimSpace(before) == "":
		updated = strings.TrimLeft(after, "\r\n")
	case strings.TrimSpace(after) == "":
		updated = strings.TrimRight(before, "\r\n") + "\n"
	default:
		updated = strings.TrimRight(before, "\r\n") + "\n\n" + strings.TrimLeft(after, "\r\n")
	}
	return updated, prev, true
}

func validateCodexSyntax(content string) error {
	starts := strings.Count(content, codexMarkerStart)
	ends := strings.Count(content, codexMarkerEnd)
	if starts != ends {
		return fmt.Errorf("mismatched scnujw-moodle marker comments (%d starts, %d ends)", starts, ends)
	}
	return nil
}
