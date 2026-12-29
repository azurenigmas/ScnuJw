package moodlemcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
)

const moodleClientID = "3f86b543c74eed80e7d72658699f6345"

var (
	sesskeyJSONRe = regexp.MustCompile(`"sesskey"\s*:\s*"([A-Za-z0-9]+)"`)
	sesskeyJSRe   = regexp.MustCompile(`M\.cfg\.sesskey\s*=\s*["']([A-Za-z0-9]+)["']`)
	gotoAppBodyRe = regexp.MustCompile(`function\s+gotoApp\s*\([^)]*\)\s*\{([\s\S]*?)\}`)
	gotoCandidates = []*regexp.Regexp{
		regexp.MustCompile(`location(?:\.href)?\s*=\s*["']([^"']+)["']`),
		regexp.MustCompile(`["']((?:https?:)?//[^"']+|[A-Za-z0-9_./?=&%-]+\?[^"']+)["']`),
		regexp.MustCompile(`["'](/[^"']+)["']`),
	}
)

// AuthRequiredError signals that automated SSO re-login failed in a way that requires
// user intervention (captcha, wrong password, missing credentials, account not found).
type AuthRequiredError struct {
	Message string
}

func (e *AuthRequiredError) Error() string {
	return e.Message
}

// IsUserActionRequired matches the same circuit-breaker conditions as Android AuthSessionManager.kt.
func IsUserActionRequired(msg string) bool {
	if strings.TrimSpace(msg) == "" {
		return false
	}
	return strings.Contains(msg, "验证码") ||
		strings.Contains(msg, "rancode") ||
		strings.Contains(msg, "密码错误") ||
		strings.Contains(msg, "账号或密码") ||
		strings.Contains(msg, "用户名或密码") ||
		strings.Contains(msg, "账号不存在") ||
		strings.Contains(msg, "用户不存在") ||
		strings.Contains(msg, "未保存统一认证账号")
}

// ResetAuthCircuit clears the SSO authentication circuit breaker after credentials are updated.
func (c *Client) ResetAuthCircuit() {
	c.ssoMu.Lock()
	c.authBroken = false
	c.authBrokenMsg = ""
	c.authNotified = false
	c.ssoMu.Unlock()
}

func (c *Client) tripAuthCircuit(msg string) error {
	c.authBroken = true
	c.authBrokenMsg = msg
	shouldNotify := !c.authNotified
	c.authNotified = true
	if shouldNotify && c.host != nil {
		c.host.Notify(plugin.NotifyRequest{
			ID:       "auth:expired",
			Title:    "统一身份认证已失效",
			Body:     msg,
			DeepLink: "scnujw://login",
		})
	}
	return &AuthRequiredError{Message: msg}
}

func (c *Client) moodleSSOEntryURL() string {
	return fmt.Sprintf(
		"%s/openapi/auth.html?client_id=%s&response_type=code&redirect_url=%s/auth/sso/login.php",
		c.ssoBase, moodleClientID, c.moodleBase,
	)
}

// EnsureMoodleSession ensures a valid Moodle web session cookie and M.cfg.sesskey are available.
// Strictly mirrors Android AuthSessionManager.kt OAuth2 login flow.
func (c *Client) EnsureMoodleSession(ctx context.Context) error {
	c.ssoMu.Lock()
	defer c.ssoMu.Unlock()

	if c.authBroken {
		return &AuthRequiredError{Message: c.authBrokenMsg}
	}

	// Fast path: check existing session on /my/ first.
	if html, landed, err := c.httpGetText(ctx, c.moodleBase+"/my/"); err == nil {
		if !onSSOLoginPage(html, landed) {
			if sk := extractSesskey(html); sk != "" {
				c.sesskey = sk
				return nil
			}
		}
	}

	entry := c.moodleSSOEntryURL()
	html, landed, err := c.httpGetText(ctx, entry)
	if err != nil {
		return fmt.Errorf("open Moodle SSO entry: %w", err)
	}

	if onSSOLoginPage(html, landed) {
		account := c.getVaultString(vaultKeyUser)
		password := c.getVaultString(vaultKeyPass)
		if account == "" || password == "" {
			return c.tripAuthCircuit("未保存统一认证账号，请在桌面端重新登录")
		}

		loginURL := c.ssoBase + "/user/login.html"
		form := url.Values{}
		form.Set("account", account)
		form.Set("password", password)

		headers := map[string]string{
			"Origin":  c.originOf(c.ssoBase),
			"Referer": firstNonEmpty(landed, loginURL),
		}
		loginHTML, loginLanded, err := c.httpPostFormText(ctx, loginURL, form, headers)
		if err != nil {
			return fmt.Errorf("SSO login request failed: %w", err)
		}

		if err := detectSSOFailure(loginHTML); err != nil {
			return c.tripAuthCircuit(err.Error())
		}
		html = loginHTML
		landed = loginLanded
	}

	if strings.Contains(html, "gotoApp") {
		target := extractGotoAppURL(html, entry, c.ssoBase)
		if targetHTML, targetLanded, err := c.httpGetText(ctx, target); err == nil {
			html = targetHTML
			landed = targetLanded
		} else {
			return fmt.Errorf("follow gotoApp redirect: %w", err)
		}
	}

	if onSSOLoginPage(html, landed) {
		return c.tripAuthCircuit("统一认证会话已失效，请在桌面端重新登录")
	}

	c.saveCookieSnapshot()

	if sk := extractSesskey(html); sk != "" {
		c.sesskey = sk
		return nil
	}
	myHTML, myLanded, err := c.httpGetText(ctx, c.moodleBase+"/my/")
	if err != nil {
		return fmt.Errorf("fetch /my/ for sesskey: %w", err)
	}
	if onSSOLoginPage(myHTML, myLanded) {
		return c.tripAuthCircuit("砺儒云会话建立失败，请在桌面端重新登录")
	}
	sk := extractSesskey(myHTML)
	if sk == "" {
		return errors.New("failed to extract M.cfg.sesskey from Moodle /my/")
	}
	c.sesskey = sk
	c.saveCookieSnapshot()
	return nil
}

// CallAJAX invokes a Moodle web AJAX function via /lib/ajax/service.php using SSO cookies and sesskey.
// On servicerequireslogin / login page response, refreshes session once and retries once.
func (c *Client) CallAJAX(ctx context.Context, fn string, args map[string]any) (json.RawMessage, error) {
	if args == nil {
		args = map[string]any{}
	}
	for attempt := 0; attempt < 2; attempt++ {
		c.ssoMu.Lock()
		sk := c.sesskey
		broken := c.authBroken
		brokenMsg := c.authBrokenMsg
		c.ssoMu.Unlock()

		if broken {
			return nil, &AuthRequiredError{Message: brokenMsg}
		}
		if sk == "" {
			if err := c.EnsureMoodleSession(ctx); err != nil {
				return nil, err
			}
			c.ssoMu.Lock()
			sk = c.sesskey
			c.ssoMu.Unlock()
		}

		data, needRelogin, err := c.doAJAXOnce(ctx, sk, fn, args)
		if err == nil {
			return data, nil
		}
		if needRelogin && attempt == 0 {
			c.ssoMu.Lock()
			c.sesskey = ""
			c.ssoMu.Unlock()
			if loginErr := c.EnsureMoodleSession(ctx); loginErr != nil {
				return nil, loginErr
			}
			continue
		}
		return nil, err
	}
	return nil, errors.New("AJAX call failed after session refresh")
}

func (c *Client) doAJAXOnce(ctx context.Context, sesskey, fn string, args map[string]any) (json.RawMessage, bool, error) {
	endpoint := fmt.Sprintf("%s/lib/ajax/service.php?sesskey=%s&info=%s",
		c.moodleBase, url.QueryEscape(sesskey), url.QueryEscape(fn))

	payload := []map[string]any{{
		"index":      0,
		"methodname": fn,
		"args":       args,
	}}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, false, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", c.originOf(c.moodleBase))
	req.Header.Set("Referer", c.moodleBase+"/my/")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("AJAX request failed: %s", RedactString(err.Error()))
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, false, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, true, errors.New("Moodle AJAX session expired")
	}
	trimmed := bytes.TrimSpace(respBody)
	if len(trimmed) == 0 {
		return nil, false, errors.New("Moodle AJAX returned empty response")
	}
	if trimmed[0] == '<' || looksLikeLoginHTML(string(trimmed)) {
		return nil, true, errors.New("Moodle AJAX returned login page")
	}

	var results []struct {
		Error     bool            `json:"error"`
		Data      json.RawMessage `json:"data"`
		Exception *MoodleError    `json:"exception"`
	}
	if err := json.Unmarshal(trimmed, &results); err != nil || len(results) == 0 {
		return nil, false, errors.New("unexpected Moodle AJAX response format")
	}
	if results[0].Error {
		if results[0].Exception != nil {
			if results[0].Exception.IsRequiresLogin() {
				return nil, true, results[0].Exception
			}
			return nil, false, results[0].Exception
		}
		return nil, false, errors.New("Moodle AJAX returned unknown error")
	}
	return results[0].Data, false, nil
}

// UploadDraftSSO uploads a file to Moodle's draft area via /repository/repository_ajax.php?action=upload.
func (c *Client) UploadDraftSSO(ctx context.Context, filename, mimetype string, data []byte, filearea string, itemid int64, contextID int64) (*UploadResult, error) {
	if filearea == "" {
		filearea = "draft"
	}
	for attempt := 0; attempt < 2; attempt++ {
		c.ssoMu.Lock()
		sk := c.sesskey
		broken := c.authBroken
		brokenMsg := c.authBrokenMsg
		c.ssoMu.Unlock()

		if broken {
			return nil, &AuthRequiredError{Message: brokenMsg}
		}
		if sk == "" {
			if err := c.EnsureMoodleSession(ctx); err != nil {
				return nil, err
			}
			c.ssoMu.Lock()
			sk = c.sesskey
			c.ssoMu.Unlock()
		}

		res, needRelogin, err := c.doUploadSSOOnce(ctx, sk, filename, mimetype, data, filearea, itemid, contextID)
		if err == nil {
			return res, nil
		}
		if needRelogin && attempt == 0 {
			c.ssoMu.Lock()
			c.sesskey = ""
			c.ssoMu.Unlock()
			if loginErr := c.EnsureMoodleSession(ctx); loginErr != nil {
				return nil, loginErr
			}
			continue
		}
		return nil, err
	}
	return nil, errors.New("SSO upload failed after session refresh")
}

func (c *Client) doUploadSSOOnce(ctx context.Context, sesskey, filename, mimetype string, data []byte, filearea string, itemid int64, contextID int64) (*UploadResult, bool, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("sesskey", sesskey)
	_ = mw.WriteField("filearea", filearea)
	_ = mw.WriteField("itemid", fmt.Sprintf("%d", itemid))
	_ = mw.WriteField("contextid", fmt.Sprintf("%d", contextID))
	_ = mw.WriteField("component", "user")
	_ = mw.WriteField("filepath", "/")
	_ = mw.WriteField("filename", filename)
	fw, err := mw.CreateFormFile("repo_upload_file", filename)
	if err != nil {
		return nil, false, err
	}
	if _, err := fw.Write(data); err != nil {
		return nil, false, err
	}
	if err := mw.Close(); err != nil {
		return nil, false, err
	}

	endpoint := c.moodleBase + "/repository/repository_ajax.php?action=upload"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &buf)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", c.originOf(c.moodleBase))
	req.Header.Set("Referer", c.moodleBase+"/my/")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("SSO upload failed: %s", RedactString(err.Error()))
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, false, err
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && (trimmed[0] == '<' || looksLikeLoginHTML(string(trimmed))) {
		return nil, true, errors.New("SSO upload session expired")
	}

	var parsed struct {
		ID        int64  `json:"id"`
		ItemID    int64  `json:"itemid"`
		File      string `json:"file"`
		Error     string `json:"error"`
		ErrorCode string `json:"errorcode"`
	}
	if err := json.Unmarshal(trimmed, &parsed); err != nil {
		return nil, false, errors.New("unexpected SSO upload response format")
	}
	if parsed.Error != "" {
		if strings.EqualFold(parsed.ErrorCode, "servicerequireslogin") || strings.EqualFold(parsed.ErrorCode, "invalidsesskey") {
			return nil, true, errors.New(RedactString(parsed.Error))
		}
		return nil, false, errors.New(RedactString(parsed.Error))
	}
	finalItemID := parsed.ItemID
	if finalItemID == 0 {
		finalItemID = parsed.ID
	}
	if finalItemID == 0 {
		finalItemID = itemid
	}
	return &UploadResult{
		ItemID:   finalItemID,
		FileName: firstNonEmpty(parsed.File, filename),
		FileSize: int64(len(data)),
		SHA256:   SHA256Hex(data),
		MimeType: mimetype,
		Source:   "sso",
	}, false, nil
}

func (c *Client) httpGetText(ctx context.Context, rawURL string) (string, string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", "", err
	}
	if err := c.validateRequestURL(u); err != nil {
		return "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", "", err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return "", "", err
	}
	return string(body), resp.Request.URL.String(), nil
}

func (c *Client) httpPostFormText(ctx context.Context, rawURL string, form url.Values, headers map[string]string) (string, string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", "", err
	}
	if err := c.validateRequestURL(u); err != nil {
		return "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return "", "", err
	}
	return string(body), resp.Request.URL.String(), nil
}

func (c *Client) originOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	return u.Scheme + "://" + u.Host
}

func detectSSOFailure(html string) error {
	switch {
	case strings.Contains(html, "rancode") || strings.Contains(html, "验证码"):
		return errors.New("登录失败次数过多，统一认证要求输入验证码，请先在浏览器完成一次登录")
	case strings.Contains(html, "密码错误") || strings.Contains(html, "账号或密码") || strings.Contains(html, "用户名或密码"):
		return errors.New("统一身份认证账号或密码错误")
	case strings.Contains(html, "用户不存在") || strings.Contains(html, "账号不存在"):
		return errors.New("统一身份认证账号不存在")
	default:
		return nil
	}
}

func onSSOLoginPage(html, landedURL string) bool {
	return strings.Contains(landedURL, "AccountService/user/login") ||
		strings.Contains(html, `name="account"`) ||
		strings.Contains(html, `name='account'`)
}

func looksLikeLoginHTML(html string) bool {
	return strings.Contains(html, "login_slogin") ||
		strings.Contains(html, "/AccountService/user/login.html") ||
		strings.Contains(html, `name="account"`) ||
		strings.Contains(html, `name='account'`)
}

func extractSesskey(html string) string {
	if m := sesskeyJSONRe.FindStringSubmatch(html); len(m) >= 2 {
		return m[1]
	}
	if m := sesskeyJSRe.FindStringSubmatch(html); len(m) >= 2 {
		return m[1]
	}
	return ""
}

func extractGotoAppURL(html, fallback, ssoBase string) string {
	src := html
	if m := gotoAppBodyRe.FindStringSubmatch(html); len(m) >= 2 {
		src = m[1]
	}
	raw := ""
	for _, re := range gotoCandidates {
		if m := re.FindStringSubmatch(src); len(m) >= 2 && strings.TrimSpace(m[1]) != "" {
			raw = strings.TrimSpace(m[1])
			break
		}
	}
	if raw == "" {
		return fallback
	}
	u, err := url.Parse(ssoBase)
	origin := "https://sso.scnu.edu.cn"
	if err == nil && u.Scheme != "" && u.Host != "" {
		origin = u.Scheme + "://" + u.Host
	}
	switch {
	case strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://"):
		return raw
	case strings.HasPrefix(raw, "//"):
		return "https:" + raw
	case strings.HasPrefix(raw, "/"):
		return origin + raw
	default:
		return strings.TrimRight(ssoBase, "/") + "/" + raw
	}
}
