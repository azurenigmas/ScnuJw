package moodlemcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
)

const (
	// DefaultMoodleBase is the official SCNU Moodle base URL.
	DefaultMoodleBase = "https://moodle.scnu.edu.cn"
	// DefaultSSOBase is the official SCNU unified authentication base URL.
	DefaultSSOBase = "https://sso.scnu.edu.cn/AccountService"

	vaultKeyToken       = "moodle_ws_token"
	vaultKeyTokenLegacy = "moodle_wstoken"
	vaultKeyUser        = "student_id"
	vaultKeyPass        = "password"
	vaultKeyCookies     = "cookie_snapshot"

	kvCapabilitiesKey = "moodle.capabilities"
	capCacheTTL       = 10 * time.Minute
	maxRedirects      = 3
)

// MoodleError represents a structured error returned by Moodle REST or AJAX APIs.
type MoodleError struct {
	Exception string `json:"exception"`
	ErrorCode string `json:"errorcode"`
	Message   string `json:"message"`
	DebugInfo string `json:"debuginfo,omitempty"`
}

func (e *MoodleError) Error() string {
	if e.ErrorCode != "" {
		return RedactString(fmt.Sprintf("%s: %s", e.ErrorCode, e.Message))
	}
	return RedactString(e.Message)
}

// IsInvalidToken reports whether the error indicates an invalid or expired wstoken.
func (e *MoodleError) IsInvalidToken() bool {
	lc := strings.ToLower(e.ErrorCode + " " + e.Message)
	return strings.Contains(lc, "invalidtoken") || strings.Contains(lc, "invalid token")
}

// IsRequiresLogin reports whether an AJAX error indicates the web session expired.
func (e *MoodleError) IsRequiresLogin() bool {
	lc := strings.ToLower(e.ErrorCode)
	return lc == "servicerequireslogin" || lc == "requireloginerror"
}

// Capabilities caches Moodle site metadata, available WS functions, and per-tool resolution.
type Capabilities struct {
	SiteName              string            `json:"site_name"`
	Release               string            `json:"release"`
	UserID                int64             `json:"userid"`
	FullName              string            `json:"fullname"`
	UserMaxUploadFileSize int64             `json:"usermaxuploadfilesize"`
	UserQuota             int64             `json:"userquota"`
	UserCanManageOwnFiles bool              `json:"usercanmanageownfiles"`
	Functions             map[string]bool   `json:"functions"`
	FunctionsCount        int               `json:"functions_count"`
	Tools                 map[string]string `json:"tools"`
	FetchedAt             time.Time         `json:"fetched_at"`
	SiteHash              string            `json:"site_hash"`
}

// UploadResult describes a file uploaded to Moodle's draft area.
type UploadResult struct {
	ItemID   int64  `json:"itemid"`
	FileName string `json:"filename"`
	FileSize int64  `json:"filesize"`
	SHA256   string `json:"sha256"`
	MimeType string `json:"mimetype"`
	Source   string `json:"source"`
}

// DownloadResult describes a file saved to the local sandbox.
type DownloadResult struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Source string `json:"source"`
}

// ClientOptions configures Moodle REST & SSO HTTP clients.
type ClientOptions struct {
	MoodleBase               string
	SSOBase                  string
	HTTPClient               *http.Client
	AllowInsecureHTTPForTest bool
	Now                      func() time.Time
}

type cookieSnapshotEntry struct {
	URL    string `json:"url"`
	Name   string `json:"name"`
	Value  string `json:"value"`
	Path   string `json:"path,omitempty"`
	Domain string `json:"domain,omitempty"`
}

// Client handles authenticated Moodle REST calls, capability probing, uploads, downloads,
// and SSO OAuth2 + AJAX fallback.
type Client struct {
	host plugin.Host

	moodleBase        string
	ssoBase           string
	moodleHost        string
	ssoHost           string
	ssoPathPrefix     string
	allowInsecureHTTP bool
	now               func() time.Time

	httpClient *http.Client
	jar        *cookiejar.Jar

	capMu sync.RWMutex
	caps  *Capabilities

	ssoMu         sync.Mutex
	sesskey       string
	authBroken    bool
	authBrokenMsg string
	authNotified  bool
}

// NewClient constructs a Moodle Client using host's Vault, KVStore, and logger.
func NewClient(host plugin.Host, opts ClientOptions) *Client {
	moodleBase := strings.TrimRight(opts.MoodleBase, "/")
	if moodleBase == "" {
		moodleBase = DefaultMoodleBase
	}
	ssoBase := strings.TrimRight(opts.SSOBase, "/")
	if ssoBase == "" {
		ssoBase = DefaultSSOBase
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}

	mu, _ := url.Parse(moodleBase)
	su, _ := url.Parse(ssoBase)
	moodleHost := ""
	if mu != nil {
		moodleHost = strings.ToLower(mu.Hostname())
	}
	ssoHost := ""
	ssoPath := ""
	if su != nil {
		ssoHost = strings.ToLower(su.Hostname())
		ssoPath = strings.TrimRight(su.Path, "/")
	}

	jar, _ := cookiejar.New(nil)
	c := &Client{
		host:              host,
		moodleBase:        moodleBase,
		ssoBase:           ssoBase,
		moodleHost:        moodleHost,
		ssoHost:           ssoHost,
		ssoPathPrefix:     ssoPath,
		allowInsecureHTTP: opts.AllowInsecureHTTPForTest,
		now:               now,
		jar:               jar,
	}

	c.loadCookieSnapshot()

	var httpClient http.Client
	if opts.HTTPClient != nil {
		httpClient = *opts.HTTPClient
	} else {
		httpClient = http.Client{Timeout: 30 * time.Second}
	}
	if httpClient.Jar == nil {
		httpClient.Jar = jar
	}
	baseRT := httpClient.Transport
	if baseRT == nil {
		baseRT = http.DefaultTransport
	}
	httpClient.Transport = &defaultUATransport{base: baseRT}
	httpClient.CheckRedirect = c.checkRedirect
	c.httpClient = &httpClient

	return c
}

const defaultBrowserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

type defaultUATransport struct {
	base http.RoundTripper
}

func (t *defaultUATransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Header.Get("User-Agent") == "" {
		req = req.Clone(req.Context())
		req.Header.Set("User-Agent", defaultBrowserUA)
	}
	return t.base.RoundTrip(req)
}

func (c *Client) checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= maxRedirects {
		return errors.New("too many redirects")
	}
	if err := c.validateRequestURL(req.URL); err != nil {
		return fmt.Errorf("blocked cross-site redirect: %w", err)
	}
	if len(via) > 0 && !strings.EqualFold(req.URL.Host, via[len(via)-1].URL.Host) {
		req.Header.Del("Authorization")
	}
	return nil
}

func (c *Client) validateRequestURL(u *url.URL) error {
	if u == nil {
		return errors.New("nil URL")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && !(c.allowInsecureHTTP && scheme == "http") {
		return errors.New("HTTPS is required")
	}
	h := strings.ToLower(u.Hostname())
	switch h {
	case c.moodleHost:
		return nil
	case c.ssoHost:
		if c.ssoPathPrefix != "" && !strings.HasPrefix(u.Path, c.ssoPathPrefix) {
			return fmt.Errorf("SSO path %q is outside allowlist %q", u.Path, c.ssoPathPrefix)
		}
		return nil
	default:
		return fmt.Errorf("host %q is not allowed", h)
	}
}

func (c *Client) getVaultString(key string) string {
	if c.host == nil || c.host.Vault() == nil {
		return ""
	}
	b, err := c.host.Vault().Get(key)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (c *Client) getMoodleToken() string {
	if tok := c.getVaultString(vaultKeyToken); tok != "" {
		return tok
	}
	return c.getVaultString(vaultKeyTokenLegacy)
}

func (c *Client) hasWSToken() bool {
	return c.getMoodleToken() != ""
}

func (c *Client) hasSSOCredentials() bool {
	return c.getVaultString(vaultKeyUser) != "" && c.getVaultString(vaultKeyPass) != ""
}

func (c *Client) hasCookieSnapshot() bool {
	return c.getVaultString(vaultKeyCookies) != ""
}

func (c *Client) hasSSOCapability() bool {
	return c.hasSSOCredentials() || c.hasCookieSnapshot()
}

func (c *Client) loadCookieSnapshot() {
	raw := c.getVaultString(vaultKeyCookies)
	if raw == "" {
		return
	}
	var entries []cookieSnapshotEntry
	if err := json.Unmarshal([]byte(raw), &entries); err == nil && len(entries) > 0 {
		byURL := make(map[string][]*http.Cookie)
		for _, e := range entries {
			if e.URL == "" || e.Name == "" {
				continue
			}
			byURL[e.URL] = append(byURL[e.URL], &http.Cookie{
				Name:   e.Name,
				Value:  e.Value,
				Path:   e.Path,
				Domain: e.Domain,
			})
		}
		for rawURL, cookies := range byURL {
			if u, err := url.Parse(rawURL); err == nil {
				c.jar.SetCookies(u, cookies)
			}
		}
	}
}

func (c *Client) saveCookieSnapshot() {
	if c.host == nil || c.host.Vault() == nil {
		return
	}
	targets := []string{c.moodleBase + "/", c.ssoBase + "/"}
	var entries []cookieSnapshotEntry
	for _, rawURL := range targets {
		u, err := url.Parse(rawURL)
		if err != nil {
			continue
		}
		for _, ck := range c.jar.Cookies(u) {
			entries = append(entries, cookieSnapshotEntry{
				URL:    rawURL,
				Name:   ck.Name,
				Value:  ck.Value,
				Path:   ck.Path,
				Domain: ck.Domain,
			})
		}
	}
	if len(entries) == 0 {
		return
	}
	if data, err := json.Marshal(entries); err == nil {
		_ = c.host.Vault().Set(vaultKeyCookies, data)
	}
}

// CachedCapabilities returns the in-memory cached Capabilities without making network calls.
func (c *Client) CachedCapabilities() *Capabilities {
	c.capMu.RLock()
	defer c.capMu.RUnlock()
	if c.caps == nil {
		return nil
	}
	return c.caps
}

// ProbeCapabilities calls core_webservice_get_site_info, computes the 22-tool availability matrix,
// and caches the result in memory and KVStore for 10 minutes.
func (c *Client) ProbeCapabilities(ctx context.Context, refresh bool) (*Capabilities, error) {
	if !refresh {
		if caps := c.getValidCachedCaps(ctx); caps != nil {
			return caps, nil
		}
	}

	raw, err := c.CallWS(ctx, "core_webservice_get_site_info", nil)
	if err != nil {
		return nil, err
	}

	var info struct {
		SiteName              string `json:"sitename"`
		Release               string `json:"release"`
		UserID                int64  `json:"userid"`
		FullName              string `json:"fullname"`
		UserMaxUploadFileSize int64  `json:"usermaxuploadfilesize"`
		UserQuota             int64  `json:"userquota"`
		UserCanManageOwnFiles bool   `json:"usercanmanageownfiles"`
		Functions             []struct {
			Name string `json:"name"`
		} `json:"functions"`
	}
	if err := json.Unmarshal(raw, &info); err != nil {
		return nil, fmt.Errorf("parse site info: %w", err)
	}

	fnSet := make(map[string]bool, len(info.Functions))
	for _, f := range info.Functions {
		if f.Name != "" {
			fnSet[f.Name] = true
		}
	}

	siteHash := SHA256Hex([]byte(fmt.Sprintf("%s|%s|%d|%d", c.moodleBase, info.Release, info.UserID, len(fnSet))))[:16]
	caps := &Capabilities{
		SiteName:              info.SiteName,
		Release:               info.Release,
		UserID:                info.UserID,
		FullName:              info.FullName,
		UserMaxUploadFileSize: info.UserMaxUploadFileSize,
		UserQuota:             info.UserQuota,
		UserCanManageOwnFiles: info.UserCanManageOwnFiles,
		Functions:             fnSet,
		FunctionsCount:        len(fnSet),
		FetchedAt:             c.now(),
		SiteHash:              siteHash,
	}
	caps.Tools = c.computeToolMatrix(caps)

	c.capMu.Lock()
	c.caps = caps
	c.capMu.Unlock()

	if c.host != nil && c.host.KV() != nil {
		if data, err := json.Marshal(caps); err == nil {
			_ = c.host.KV().SetPluginKV(ctx, PluginID, kvCapabilitiesKey, string(data))
		}
	}
	return caps, nil
}

func (c *Client) getValidCachedCaps(ctx context.Context) *Capabilities {
	now := c.now()
	c.capMu.RLock()
	mem := c.caps
	c.capMu.RUnlock()
	if mem != nil && now.Sub(mem.FetchedAt) < capCacheTTL {
		mem.Tools = c.computeToolMatrix(mem)
		return mem
	}

	if c.host != nil && c.host.KV() != nil {
		raw, found, err := c.host.KV().GetPluginKV(ctx, PluginID, kvCapabilitiesKey)
		if err == nil && found && raw != "" {
			var disk CapsCompat
			if json.Unmarshal([]byte(raw), &disk) == nil && now.Sub(disk.FetchedAt) < capCacheTTL {
				caps := (*Capabilities)(&disk)
				caps.Tools = c.computeToolMatrix(caps)
				c.capMu.Lock()
				c.caps = caps
				c.capMu.Unlock()
				return caps
			}
		}
	}
	return nil
}

type CapsCompat Capabilities

func (c *Client) computeToolMatrix(caps *Capabilities) map[string]string {
	has := func(fns ...string) bool {
		for _, fn := range fns {
			if caps.Functions[fn] {
				return true
			}
		}
		return false
	}
	hasSSO := c.hasSSOCapability()
	pick := func(wsOK bool, ssoFallback bool) string {
		if wsOK {
			return "wstoken"
		}
		if ssoFallback && hasSSO {
			return "sso"
		}
		return "unavailable"
	}

	matrix := make(map[string]string, 22)
	// 14 Read tools
	matrix["moodle_site_info"] = pick(has("core_webservice_get_site_info") || c.hasWSToken(), false)
	matrix["moodle_list_courses"] = pick(has("core_course_get_enrolled_courses_by_timeline_classification", "core_enrol_get_users_courses"), false)
	matrix["moodle_course_contents"] = pick(has("core_course_get_contents"), false)
	matrix["moodle_assignments"] = pick(has("mod_assign_get_assignments"), false)
	matrix["moodle_assignment_detail"] = pick(has("mod_assign_get_submission_status", "mod_assign_get_assignments"), false)
	matrix["moodle_quizzes"] = pick(has("mod_quiz_get_quizzes_by_courses"), false)
	matrix["moodle_quiz_attempts"] = pick(has("mod_quiz_get_user_attempts"), false)
	matrix["moodle_announcements"] = pick(has("mod_forum_get_forums_by_courses") && has("mod_forum_get_forum_discussions"), false)
	matrix["moodle_forum_discussions"] = pick(has("mod_forum_get_forum_discussions"), false)
	matrix["moodle_forum_posts"] = pick(has("mod_forum_get_discussion_posts"), false)
	matrix["moodle_messages"] = pick(has("core_message_get_conversations", "core_message_get_conversation_messages", "core_message_get_messages"), true)
	matrix["moodle_upcoming"] = pick(has("mod_assign_get_assignments", "mod_quiz_get_quizzes_by_courses", "core_calendar_get_action_events_by_timesort"), false)
	matrix["moodle_calendar_events"] = pick(has("core_calendar_get_action_events_by_timesort", "core_calendar_get_calendar_events"), false)
	matrix["moodle_grades"] = pick(has("core_grades_get_grades", "mod_assign_get_submission_status"), false)

	// 6 Write tools
	// webservice/upload.php is available when wstoken allows file uploads; fallback to SSO repository_ajax.php.
	matrix["moodle_draft_upload"] = pick(caps.UserCanManageOwnFiles && c.hasWSToken(), true)
	matrix["moodle_assignment_save_submission"] = pick(has("mod_assign_save_submission"), true)
	matrix["moodle_assignment_submit"] = pick(has("mod_assign_submit_for_grading"), true)
	matrix["moodle_assignment_remove_submission"] = pick(has("mod_assign_remove_submission"), true)
	matrix["moodle_message_send"] = pick(has("core_message_send_instant_messages"), true)
	matrix["moodle_forum_reply"] = pick(has("mod_forum_add_discussion_post", "mod_forum_add_discussion"), true)

	// 2 Auxiliary tools
	matrix["moodle_mark_read"] = pick(has("core_message_mark_message_read"), true)
	matrix["moodle_download_file"] = pick(c.hasWSToken(), true)
	return matrix
}

// CallWS calls a Moodle REST webservice function using the stored wstoken.
func (c *Client) CallWS(ctx context.Context, fn string, params url.Values) (json.RawMessage, error) {
	token := c.getMoodleToken()
	if token == "" {
		return nil, errors.New("moodle wstoken is not bound")
	}

	form := url.Values{}
	for k, vals := range params {
		for _, v := range vals {
			form.Add(k, v)
		}
	}
	form.Set("wstoken", token)
	form.Set("moodlewsrestformat", "json")
	form.Set("wsfunction", fn)

	endpoint := c.moodleBase + "/webservice/rest/server.php"
	reqURL, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	if err := c.validateRequestURL(reqURL); err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("moodle request failed: %s", RedactString(err.Error()))
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 32*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("read moodle response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("moodle returned HTTP %d", resp.StatusCode)
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, errors.New("moodle returned empty response")
	}
	if !json.Valid(trimmed) {
		return nil, errors.New("moodle response is not valid JSON")
	}

	// Check Moodle error envelope object.
	if trimmed[0] == '{' {
		var mErr MoodleError
		if json.Unmarshal(trimmed, &mErr) == nil && (mErr.Exception != "" || mErr.ErrorCode != "") {
			return nil, &mErr
		}
	}
	return json.RawMessage(trimmed), nil
}

// UploadDraftWS uploads a file via Moodle's webservice/upload.php endpoint.
func (c *Client) UploadDraftWS(ctx context.Context, filename, mimetype string, data []byte, filearea string, itemid int64) (*UploadResult, error) {
	token := c.getMoodleToken()
	if token == "" {
		return nil, errors.New("moodle wstoken is not bound")
	}
	if filearea == "" {
		filearea = "draft"
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("token", token)
	_ = mw.WriteField("filearea", filearea)
	_ = mw.WriteField("itemid", fmt.Sprintf("%d", itemid))
	_ = mw.WriteField("filepath", "/")
	_ = mw.WriteField("filename", filename)
	fw, err := mw.CreateFormFile("file_1", filename)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(data); err != nil {
		return nil, err
	}
	if err := mw.Close(); err != nil {
		return nil, err
	}

	endpoint := c.moodleBase + "/webservice/upload.php"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("upload failed: %s", RedactString(err.Error()))
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("upload returned HTTP %d", resp.StatusCode)
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var mErr MoodleError
		if json.Unmarshal(trimmed, &mErr) == nil && (mErr.Exception != "" || mErr.ErrorCode != "" || mErr.Message != "") && !strings.Contains(string(trimmed), `"itemid"`) {
			return nil, &mErr
		}
	}

	var list []struct {
		ItemID   int64  `json:"itemid"`
		FileName string `json:"filename"`
		FileSize int64  `json:"filesize"`
	}
	if err := json.Unmarshal(trimmed, &list); err != nil || len(list) == 0 {
		var single struct {
			ItemID   int64  `json:"itemid"`
			FileName string `json:"filename"`
			FileSize int64  `json:"filesize"`
		}
		if err2 := json.Unmarshal(trimmed, &single); err2 != nil || single.ItemID == 0 {
			return nil, errors.New("unexpected upload response format")
		}
		return &UploadResult{
			ItemID:   single.ItemID,
			FileName: firstNonEmpty(single.FileName, filename),
			FileSize: int64(len(data)),
			SHA256:   SHA256Hex(data),
			MimeType: mimetype,
			Source:   "wstoken",
		}, nil
	}
	return &UploadResult{
		ItemID:   list[0].ItemID,
		FileName: firstNonEmpty(list[0].FileName, filename),
		FileSize: int64(len(data)),
		SHA256:   SHA256Hex(data),
		MimeType: mimetype,
		Source:   "wstoken",
	}, nil
}

// DownloadFile validates rawURL, downloads it into downloadDir sandbox, and returns path/size/sha256.
func (c *Client) DownloadFile(ctx context.Context, rawURL, coursePart, saveAs, downloadDir string) (*DownloadResult, error) {
	token := c.getMoodleToken()
	useSSO := token == ""
	normalized, err := ValidateDownloadURL(rawURL, c.moodleHost, c.allowInsecureHTTP, useSSO, !useSSO)
	if err != nil {
		return nil, err
	}

	if saveAs == "" {
		u, _ := url.Parse(normalized)
		parts := strings.Split(u.Path, "/")
		saveAs = parts[len(parts)-1]
	}
	destPath, err := SafeDownloadPath(downloadDir, coursePart, saveAs)
	if err != nil {
		return nil, err
	}

	reqURL := normalized
	source := "sso"
	if !useSSO && strings.Contains(normalized, "/webservice/pluginfile.php") {
		u, _ := url.Parse(normalized)
		q := u.Query()
		q.Set("token", token)
		u.RawQuery = q.Encode()
		reqURL = u.String()
		source = "wstoken"
	} else {
		if err := c.EnsureMoodleSession(ctx); err != nil {
			return nil, err
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download failed: %s", RedactString(err.Error()))
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0o700); err != nil {
		return nil, fmt.Errorf("create download directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(destPath), ".scnujw-dl-*")
	if err != nil {
		return nil, fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()

	hasher := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(resp.Body, 256*1024*1024))
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, fmt.Errorf("save download: %w", err)
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		return nil, fmt.Errorf("finalize download: %w", err)
	}

	return &DownloadResult{
		Path:   destPath,
		Size:   n,
		SHA256: hex.EncodeToString(hasher.Sum(nil)),
		Source: source,
	}, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
