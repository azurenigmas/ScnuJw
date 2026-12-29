package moodlemcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var (
	hexTokenRe    = regexp.MustCompile(`\b[a-fA-F0-9]{32}\b`)
	kvSecretRe    = regexp.MustCompile(`(?i)\b(wstoken|token|sesskey|password|cookie|authorization|x-authorization)\s*[:=]\s*([^\s&,;"']+)`)
	scriptStyleRe = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)>`)
	blockBreakRe  = regexp.MustCompile(`(?i)</?(br|p|div|li|tr|h[1-6]|blockquote)\b[^>]*>`)
	htmlTagRe     = regexp.MustCompile(`<[^>]+>`)
	multiSpaceRe  = regexp.MustCompile(`[ \t\r\f\v]+`)
	multiNLRe     = regexp.MustCompile(`\n{3,}`)
)

var sensitiveKeys = map[string]bool{
	"wstoken":         true,
	"token":           true,
	"sesskey":         true,
	"password":        true,
	"cookie":          true,
	"authorization":   true,
	"x-authorization": true,
	"confirm_token":   true,
}

// RedactString strips sensitive query/header values and 32-char hex Moodle tokens.
func RedactString(s string) string {
	if s == "" {
		return s
	}
	s = kvSecretRe.ReplaceAllString(s, "$1=***")
	s = hexTokenRe.ReplaceAllString(s, "***")
	return s
}

// StripTokenFromURL removes token, wstoken, and sesskey query parameters from a URL string.
func StripTokenFromURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return RedactString(raw)
	}
	q := u.Query()
	changed := false
	for k := range q {
		lk := strings.ToLower(k)
		if lk == "token" || lk == "wstoken" || lk == "sesskey" {
			q.Del(k)
			changed = true
		}
	}
	if changed {
		u.RawQuery = q.Encode()
	}
	return u.String()
}

// ArgsDigest returns the first 12 hex characters of SHA-256 over raw JSON arguments.
func ArgsDigest(args json.RawMessage) string {
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	sum := sha256.Sum256(args)
	return hex.EncodeToString(sum[:])[:12]
}

// SHA256Hex computes the full lowercase hex SHA-256 digest of data.
func SHA256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// PlainText converts HTML snippets from Moodle into clean plain text using only stdlib.
func PlainText(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	s := scriptStyleRe.ReplaceAllString(raw, " ")
	s = blockBreakRe.ReplaceAllString(s, "\n")
	s = htmlTagRe.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(multiSpaceRe.ReplaceAllString(line, " "))
		if line != "" {
			out = append(out, line)
		}
	}
	joined := strings.Join(out, "\n")
	joined = multiNLRe.ReplaceAllString(joined, "\n\n")
	return strings.TrimSpace(joined)
}

// TruncateRunes truncates s to at most maxRunes runes.
func TruncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

// TimeInfo formats a Unix epoch second timestamp into both epoch and local ISO8601.
func TimeInfo(epochSec int64) map[string]any {
	if epochSec <= 0 {
		return map[string]any{
			"epoch": 0,
			"iso":   "",
		}
	}
	if epochSec > 100_000_000_000 {
		epochSec /= 1000
	}
	t := time.Unix(epochSec, 0).In(time.Local)
	return map[string]any{
		"epoch": epochSec,
		"iso":   t.Format(time.RFC3339),
	}
}

// RedactAttr is a slog ReplaceAttr helper that masks sensitive fields and 32-char hex tokens.
func RedactAttr(_ []string, a slog.Attr) slog.Attr {
	if sensitiveKeys[strings.ToLower(a.Key)] {
		return slog.String(a.Key, "***")
	}
	switch a.Value.Kind() {
	case slog.KindString:
		return slog.String(a.Key, RedactString(a.Value.String()))
	case slog.KindAny:
		if err, ok := a.Value.Any().(error); ok && err != nil {
			return slog.String(a.Key, RedactString(err.Error()))
		}
	}
	return a
}

// NewRedactedHandler wraps an slog.Handler to sanitize log messages and attributes.
type RedactHandler struct {
	inner slog.Handler
}

// WrapRedactedHandler wraps inner so sensitive values are never emitted.
func WrapRedactedHandler(inner slog.Handler) slog.Handler {
	return &RedactHandler{inner: inner}
}

func (h *RedactHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *RedactHandler) Handle(ctx context.Context, r slog.Record) error {
	clean := slog.NewRecord(r.Time, r.Level, RedactString(r.Message), r.PC)
	r.Attrs(func(a slog.Attr) bool {
		clean.AddAttrs(RedactAttr(nil, a))
		return true
	})
	return h.inner.Handle(ctx, clean)
}

func (h *RedactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		out[i] = RedactAttr(nil, a)
	}
	return &RedactHandler{inner: h.inner.WithAttrs(out)}
}

func (h *RedactHandler) WithGroup(name string) slog.Handler {
	return &RedactHandler{inner: h.inner.WithGroup(name)}
}
