package moodlemcp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
)

const (
	// WriteModeReadOnly disables all mutating tools.
	WriteModeReadOnly = "readonly"
	// WriteModeConfirm allows T1 writes directly and requires dry_run + confirm_token for T2 writes.
	WriteModeConfirm = "confirm"
	// WriteModeAllow allows writes when explicitly enabled by the user (still validates submission statement for W3/W4).
	WriteModeAllow = "allow"

	hmacVaultKey = "moodle_mcp_hmac_key"
	confirmTTL   = 5 * time.Minute
)

// Standard MCP tool error codes returned in error envelopes.
const (
	ErrCodeInvalidArgs        = "invalid_args"
	ErrCodeForbidden          = "forbidden"
	ErrCodeUnavailable        = "capability_unavailable"
	ErrCodeAuthRequired       = "auth_requires_user_action"
	ErrCodeRateLimited        = "rate_limited"
	ErrCodeConfirmRequired    = "confirm_required"
	ErrCodeConfirmInvalid     = "invalid_confirm_token"
	ErrCodeConfirmExpired     = "confirm_token_expired"
	ErrCodeConfirmReplayed    = "confirm_token_replayed"
	ErrCodeDraftChanged       = "draft_changed"
	ErrCodeOverdue            = "assignment_overdue"
	ErrCodeUploadRejected     = "upload_rejected"
	ErrCodeURLRejected        = "url_rejected"
	ErrCodeUpstreamError      = "upstream_error"
	ErrCodeReadOnlyMode       = "read_only_mode"
)

var dangerousExtensions = map[string]bool{
	".exe": true,
	".bat": true,
	".cmd": true,
	".ps1": true,
	".scr": true,
	".vbs": true,
	".js":  true,
	".msi": true,
}

// ValidateUploadFile validates filename extension and byte size against limits.
func ValidateUploadFile(filename string, size int64, maxBytes int64) error {
	clean := strings.TrimSpace(filename)
	if clean == "" {
		return errors.New("filename is required")
	}
	if strings.ContainsAny(clean, `/\`) || clean == "." || clean == ".." {
		return errors.New("filename must not contain path separators")
	}
	trimmed := strings.TrimRight(clean, ". ")
	ext := strings.ToLower(filepath.Ext(trimmed))
	if dangerousExtensions[ext] {
		return fmt.Errorf("file extension %q is blocked by security policy", ext)
	}
	if size <= 0 {
		return errors.New("file content must not be empty")
	}
	if maxBytes > 0 && size > maxBytes {
		return fmt.Errorf("file size %d exceeds maximum allowed %d bytes", size, maxBytes)
	}
	return nil
}

// SafeLocalPath resolves localPath and verifies it stays strictly within rootDir (no traversal or symlink escape).
func SafeLocalPath(rootDir, localPath string) (string, error) {
	if strings.TrimSpace(rootDir) == "" {
		return "", errors.New("authorized root directory is not configured")
	}
	if strings.TrimSpace(localPath) == "" {
		return "", errors.New("local_path is required")
	}
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return "", fmt.Errorf("resolve root dir: %w", err)
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		realRoot = absRoot
	}
	absTarget, err := filepath.Abs(localPath)
	if err != nil {
		return "", fmt.Errorf("resolve local path: %w", err)
	}
	realTarget, err := filepath.EvalSymlinks(absTarget)
	if err != nil {
		return "", fmt.Errorf("access local path: %w", err)
	}
	rel, err := filepath.Rel(realRoot, realTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errors.New("local_path is outside authorized directory")
	}
	return realTarget, nil
}

// SanitizeFileName removes path separators and unsafe characters from filenames.
func SanitizeFileName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	parts := strings.Split(name, "/")
	base := parts[len(parts)-1]
	base = strings.TrimSpace(base)
	base = strings.Map(func(r rune) rune {
		switch r {
		case '<', '>', ':', '"', '|', '?', '*', 0:
			return '_'
		default:
			if r < 32 {
				return '_'
			}
			return r
		}
	}, base)
	base = strings.Trim(base, ". ")
	if base == "" {
		return "file"
	}
	return base
}

// SafeDownloadPath builds a sandboxed destination path under downloadDir.
func SafeDownloadPath(downloadDir, coursePart, filename string) (string, error) {
	if strings.TrimSpace(downloadDir) == "" {
		return "", errors.New("download directory is not configured")
	}
	if strings.Contains(filename, "..") || strings.Contains(coursePart, "..") {
		return "", errors.New("path traversal is not allowed")
	}
	if filepath.IsAbs(filename) || strings.HasPrefix(filename, "/") || strings.HasPrefix(filename, "\\") {
		return "", errors.New("absolute save path is not allowed")
	}

	absRoot, err := filepath.Abs(downloadDir)
	if err != nil {
		return "", err
	}
	safeName := SanitizeFileName(filename)
	target := filepath.Join(absRoot, safeName)
	if strings.TrimSpace(coursePart) != "" {
		safeCourse := SanitizeFileName(coursePart)
		target = filepath.Join(absRoot, safeCourse, safeName)
	}
	rel, err := filepath.Rel(absRoot, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errors.New("destination escapes download sandbox")
	}
	return target, nil
}

// ValidateDownloadURL checks that rawURL matches Moodle host/scheme/path allowlists and normalizes
// /pluginfile.php to /webservice/pluginfile.php when normalizeForWS is true.
func ValidateDownloadURL(rawURL string, allowedHost string, allowInsecureHTTP bool, allowDraft bool, normalizeForWS bool) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}
	if u.User != nil {
		return "", errors.New("URL userinfo is not allowed")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && !(allowInsecureHTTP && scheme == "http") {
		return "", errors.New("only HTTPS URLs are allowed")
	}
	expectedHost := strings.ToLower(allowedHost)
	if strings.ToLower(u.Hostname()) != expectedHost {
		return "", fmt.Errorf("host %q is not in allowlist", u.Hostname())
	}
	if !allowInsecureHTTP {
		port := u.Port()
		if port != "" && port != "443" {
			return "", fmt.Errorf("port %q is not allowed", port)
		}
	}

	p := u.EscapedPath()
	isPlugin := p == "/pluginfile.php" || strings.HasPrefix(p, "/pluginfile.php/")
	isWSPlugin := p == "/webservice/pluginfile.php" || strings.HasPrefix(p, "/webservice/pluginfile.php/")
	isDraft := allowDraft && (p == "/draftfile.php" || strings.HasPrefix(p, "/draftfile.php/"))
	if !isPlugin && !isWSPlugin && !isDraft {
		return "", fmt.Errorf("path %q is not in allowlist", p)
	}

	if normalizeForWS && isPlugin {
		u.Path = "/webservice" + u.Path
		u.RawPath = ""
	}
	u.Fragment = ""
	q := u.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if lk == "token" || lk == "wstoken" || lk == "sesskey" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

type confirmPayload struct {
	Tool   string `json:"t"`
	Target string `json:"g"`
	Digest string `json:"d"`
	Nonce  string `json:"n"`
	Exp    int64  `json:"e"`
}

// ConfirmManager issues and verifies single-use HMAC-SHA256 confirm tokens.
type ConfirmManager struct {
	mu       sync.Mutex
	key      []byte
	consumed map[string]time.Time
	now      func() time.Time
}

// NewConfirmManager loads or generates an HMAC key stored in vault (or ephemeral when vault is nil).
func NewConfirmManager(v plugin.Vault) *ConfirmManager {
	key := loadOrInitHMACKey(v)
	return &ConfirmManager{
		key:      key,
		consumed: make(map[string]time.Time),
		now:      time.Now,
	}
}

func loadOrInitHMACKey(v plugin.Vault) []byte {
	if v != nil {
		if raw, err := v.Get(hmacVaultKey); err == nil && len(raw) >= 32 {
			return append([]byte(nil), raw[:32]...)
		}
	}
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	if v != nil {
		_ = v.Set(hmacVaultKey, key)
	}
	return key
}

// Issue creates a 5-minute single-use confirm token bound to tool, target, and payloadDigest.
func (m *ConfirmManager) Issue(tool, target, payloadDigest string) (token string, nonce string, expiresAt time.Time, err error) {
	nonceBytes := make([]byte, 12)
	if _, err := rand.Read(nonceBytes); err != nil {
		return "", "", time.Time{}, err
	}
	nonce = hex.EncodeToString(nonceBytes)
	expiresAt = m.now().Add(confirmTTL)

	payload := confirmPayload{
		Tool:   tool,
		Target: target,
		Digest: payloadDigest,
		Nonce:  nonce,
		Exp:    expiresAt.Unix(),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", "", time.Time{}, err
	}
	enc := base64.RawURLEncoding.EncodeToString(raw)

	m.mu.Lock()
	mac := m.signLocked(enc)
	m.mu.Unlock()

	sig := base64.RawURLEncoding.EncodeToString(mac)
	return enc + "." + sig, nonce, expiresAt, nil
}

// VerifyAndConsume validates signature, expiry, bindings, and single-use semantics.
// Regardless of subsequent tool execution outcome, a verified nonce is consumed immediately.
func (m *ConfirmManager) VerifyAndConsume(token, tool, target, payloadDigest string) (string, string, error) {
	parts := strings.Split(strings.TrimSpace(token), ".")
	if len(parts) != 2 {
		return "", ErrCodeConfirmInvalid, errors.New("confirm_token format is invalid")
	}
	enc, sigEnc := parts[0], parts[1]
	sig, err := base64.RawURLEncoding.DecodeString(sigEnc)
	if err != nil {
		return "", ErrCodeConfirmInvalid, errors.New("confirm_token signature encoding is invalid")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	expectedMAC := m.signLocked(enc)
	if !hmac.Equal(sig, expectedMAC) {
		return "", ErrCodeConfirmInvalid, errors.New("confirm_token signature mismatch")
	}

	raw, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil {
		return "", ErrCodeConfirmInvalid, errors.New("confirm_token payload encoding is invalid")
	}
	var p confirmPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", ErrCodeConfirmInvalid, errors.New("confirm_token payload is invalid")
	}

	now := m.now()
	m.gcLocked(now)

	if now.Unix() > p.Exp {
		return p.Nonce, ErrCodeConfirmExpired, errors.New("confirm_token has expired")
	}
	if _, used := m.consumed[p.Nonce]; used {
		return p.Nonce, ErrCodeConfirmReplayed, errors.New("confirm_token has already been used")
	}
	if p.Tool != tool || p.Target != target || p.Digest != payloadDigest {
		return p.Nonce, ErrCodeConfirmInvalid, errors.New("confirm_token does not match target or current payload digest")
	}

	m.consumed[p.Nonce] = time.Unix(p.Exp, 0).Add(confirmTTL)
	return p.Nonce, "", nil
}

func (m *ConfirmManager) signLocked(enc string) []byte {
	h := hmac.New(sha256.New, m.key)
	_, _ = h.Write([]byte(enc))
	return h.Sum(nil)
}

func (m *ConfirmManager) gcLocked(now time.Time) {
	for n, exp := range m.consumed {
		if now.After(exp) {
			delete(m.consumed, n)
		}
	}
}

type bucket struct {
	capacity   float64
	tokens     float64
	refillRate float64 // tokens per second
	last       time.Time
}

func newBucket(cap int, window time.Duration, now time.Time) *bucket {
	return &bucket{
		capacity:   float64(cap),
		tokens:     float64(cap),
		refillRate: float64(cap) / window.Seconds(),
		last:       now,
	}
}

func (b *bucket) take(now time.Time) (bool, int64) {
	elapsed := now.Sub(b.last).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * b.refillRate
		if b.tokens > b.capacity {
			b.tokens = b.capacity
		}
		b.last = now
	}
	if b.tokens >= 1.0 {
		b.tokens -= 1.0
		return true, 0
	}
	needed := 1.0 - b.tokens
	waitSec := needed / b.refillRate
	waitMS := int64(waitSec * 1000)
	if waitMS < 100 {
		waitMS = 100
	}
	return false, waitMS
}

// RateLimiter enforces token-bucket limits for global and sensitive write operations.
type RateLimiter struct {
	mu      sync.Mutex
	now     func() time.Time
	global  *bucket
	message *bucket
	forum   *bucket
	submit  map[string]*bucket
}

// NewRateLimiter creates the default moodle-mcp rate limiter.
func NewRateLimiter() *RateLimiter {
	now := time.Now()
	return &RateLimiter{
		now:     time.Now,
		global:  newBucket(30, time.Minute, now),
		message: newBucket(5, time.Minute, now),
		forum:   newBucket(10, 10*time.Minute, now),
		submit:  make(map[string]*bucket),
	}
}

// Allow checks and consumes global and per-tool tokens for the given tool and optional target (e.g., assignid).
func (r *RateLimiter) Allow(tool, target string) (bool, int64) {
	if ok, wait := r.AllowGlobal(); !ok {
		return false, wait
	}
	return r.AllowWrite(tool, target)
}

// AllowGlobal checks and consumes one token from the global 30/min bucket.
func (r *RateLimiter) AllowGlobal() (bool, int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.global.take(r.now())
}

// AllowWrite checks and consumes one token from the tool-specific write rate-limit bucket.
// This should be called only for real executions (not dry-run plans) so dry_run -> confirm works immediately.
func (r *RateLimiter) AllowWrite(tool, target string) (bool, int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()

	switch tool {
	case "moodle_assignment_submit":
		if target != "" {
			b, exists := r.submit[target]
			if !exists {
				b = newBucket(1, 60*time.Second, now)
				r.submit[target] = b
			}
			if ok, wait := b.take(now); !ok {
				return false, wait
			}
		}
	case "moodle_message_send":
		if ok, wait := r.message.take(now); !ok {
			return false, wait
		}
	case "moodle_forum_reply":
		if ok, wait := r.forum.take(now); !ok {
			return false, wait
		}
	}
	return true, 0
}

func okEnvelope(data any, elapsedMS int64, cached bool, source string) map[string]any {
	return map[string]any{
		"ok":   true,
		"data": data,
		"meta": map[string]any{
			"elapsed_ms": elapsedMS,
			"cached":     cached,
			"source":     source,
		},
	}
}

func errEnvelope(code, message, hint, capability string, extra map[string]any) map[string]any {
	errObj := map[string]any{
		"code":    code,
		"message": RedactString(message),
	}
	if hint != "" {
		errObj["hint"] = hint
	}
	if capability != "" {
		errObj["capability"] = capability
	}
	for k, v := range extra {
		errObj[k] = v
	}
	return map[string]any{
		"ok":    false,
		"error": errObj,
	}
}
