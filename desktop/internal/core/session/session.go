package session

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/vault"
)

const (
	JwxtBase   = "https://jwxt.scnu.edu.cn"
	SSOBase    = "https://sso.scnu.edu.cn/AccountService"
	MoodleBase = "https://moodle.scnu.edu.cn"

	JwxtSSOEntry   = SSOBase + "/openapi/auth.html?client_id=9347e8e342e93da94c8ecf27a9de2599&response_type=code&redirect_url=" + JwxtBase + "/sso/oauthLogin"
	MoodleSSOEntry = SSOBase + "/openapi/auth.html?client_id=3f86b543c74eed80e7d72658699f6345&response_type=code&redirect_url=" + MoodleBase + "/auth/sso/login.php"

	// MoodleService uses 「砺」(stone radical), never 「励」.
	MoodleService         = "砺儒小课堂"
	MoodleFallbackService = "Moodle mobile web service"
	moodleManageURL       = MoodleBase + "/user/managetoken.php"

	headerRelogin = "X-Scnu-Relogin"
)

var (
	tokenRegex = regexp.MustCompile(`(?i)\b[a-f0-9]{32}\b`)

	gotoAppFuncRe = regexp.MustCompile(`(?s)function\s+gotoApp\s*\([^)]*\)\s*\{(.*?)\}`)
	gotoCandRes   = []*regexp.Regexp{
		regexp.MustCompile(`location(?:\.href)?\s*=\s*["']([^"']+)["']`),
		regexp.MustCompile(`["']((?:https?:)?//[^"']+|[A-Za-z0-9_./?=&%-]+\?[^"']+)["']`),
		regexp.MustCompile(`["'](/[^"']+)["']`),
	}

	redactParamRe  = regexp.MustCompile(`(?i)((?:password|wstoken|token|code|authorization|jsessionid|cookie)=)([^&\s"';]+)`)
	redactHeaderRe = regexp.MustCompile(`(?i)((?:authorization|x-authorization|cookie|set-cookie)\s*:\s*)([^\r\n]+)`)
)

// SessionExpiredError indicates the session cannot proceed without re-authentication.
// When RequiresUserAction is true (wrong password, captcha, missing account),
// background sync must trip its circuit breaker and prompt the user.
type SessionExpiredError struct {
	Message            string
	RequiresUserAction bool
}

func (e *SessionExpiredError) Error() string { return e.Message }

// IsUserActionRequired inspects an error message for fatal authentication conditions.
func IsUserActionRequired(msg string) bool {
	if strings.TrimSpace(msg) == "" {
		return false
	}
	for _, kw := range []string{
		"验证码", "密码错误", "账号或密码", "用户名或密码",
		"账号不存在", "用户不存在", "未保存统一认证账号",
	} {
		if strings.Contains(msg, kw) {
			return true
		}
	}
	return false
}

// Manager coordinates OAuth2 SSO login, persistent multi-domain cookies,
// silent 2-hour JWXT session renewal, and Moodle wstoken lifecycle.
type Manager struct {
	vault          *vault.Vault
	cookieJar      *MultiDomainCookieJar
	moodleBase     string
	reloginMu      sync.Mutex
	traceMu        sync.RWMutex
	lastAuthTrace  []string
	authClient     *http.Client
	reloginClient  *http.Client
	businessClient *http.Client
	slowClient     *http.Client
}

// NewManager creates a Manager backed by v. All HTTP clients reject plaintext HTTP.
func NewManager(v *vault.Vault) *Manager {
	jar := NewMultiDomainCookieJar(
		func() string {
			if v == nil {
				return ""
			}
			return v.CookieSnapshot()
		},
		func(s string) {
			if v != nil {
				_ = v.SetCookieSnapshot(s)
			}
		},
		time.Second,
	)

	m := &Manager{
		vault:      v,
		cookieJar:  jar,
		moodleBase: MoodleBase,
	}

	httpsBase := &httpsOnlyTransport{base: &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 15 * time.Second,
	}}

	m.authClient = &http.Client{
		Jar:       jar,
		Transport: httpsBase,
		Timeout:   60 * time.Second,
	}
	m.reloginClient = &http.Client{
		Jar:       jar,
		Transport: httpsBase,
		Timeout:   30 * time.Second,
	}
	m.businessClient = &http.Client{
		Jar: jar,
		Transport: &silentReLoginTransport{
			mgr:  m,
			base: httpsBase,
		},
		Timeout: 60 * time.Second,
	}
	m.slowClient = &http.Client{
		Jar: jar,
		Transport: &silentReLoginTransport{
			mgr:  m,
			base: httpsBase,
		},
		Timeout: 90 * time.Second,
	}
	return m
}

func (m *Manager) Vault() *vault.Vault               { return m.vault }
func (m *Manager) CookieJar() *MultiDomainCookieJar  { return m.cookieJar }
func (m *Manager) AuthClient() *http.Client          { return m.authClient }
func (m *Manager) BusinessClient() *http.Client      { return m.businessClient }
func (m *Manager) SlowClient() *http.Client          { return m.slowClient }
func (m *Manager) HasJwxtSession() bool              { return m.cookieJar.HasSession("jwxt.scnu.edu.cn") }
func (m *Manager) HasMoodleSession() bool            { return m.cookieJar.HasSession("moodle.scnu.edu.cn") }

// LastAuthorizeTrace returns a sanitized trace of the last AuthorizeCode call (no codes or secrets).
func (m *Manager) LastAuthorizeTrace() []string {
	m.traceMu.RLock()
	defer m.traceMu.RUnlock()
	cp := make([]string, len(m.lastAuthTrace))
	copy(cp, m.lastAuthTrace)
	return cp
}

func (m *Manager) setTrace(trace []string) {
	m.traceMu.Lock()
	m.lastAuthTrace = append([]string(nil), trace...)
	m.traceMu.Unlock()
}

// EnsureJwxtSessionAlive verifies the JWXT session is valid (and lets silent re-login renew if needed).
func (m *Manager) EnsureJwxtSessionAlive(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, JwxtBase+"/xtgl/index_initMenu.html", nil)
	if err != nil {
		return err
	}
	body, _, err := doRead(m.businessClient, req)
	if err != nil {
		return err
	}
	if looksLikeLoginPage(body) {
		return &SessionExpiredError{Message: "教务会话已失效，请重新登录", RequiresUserAction: true}
	}
	return nil
}

// LoginJwxtViaSSO performs the full OAuth2 SSO flow to obtain a JWXT JSESSIONID.
func (m *Manager) LoginJwxtViaSSO(ctx context.Context, account, password string, useFastClient bool) error {
	m.reloginMu.Lock()
	defer m.reloginMu.Unlock()

	if strings.TrimSpace(account) == "" {
		return errors.New("学号不能为空")
	}
	if password == "" {
		return errors.New("密码不能为空")
	}

	client := m.authClient
	if useFastClient {
		client = m.reloginClient
	}

	// 1. Initialize JWXT pre-auth cookie using GET (HEAD is blocked by WAF with 403).
	req1, err := http.NewRequestWithContext(ctx, http.MethodGet, JwxtBase+"/", nil)
	if err != nil {
		return err
	}
	if _, _, err := doRead(client, req1); err != nil {
		return err
	}

	// 2. Trigger OAuth2 authorization redirect to land on the SSO login page.
	req2, err := http.NewRequestWithContext(ctx, http.MethodGet, JwxtSSOEntry, nil)
	if err != nil {
		return err
	}
	if _, _, err := doRead(client, req2); err != nil {
		return err
	}

	// 3. Submit credentials over HTTPS TLS.
	form := url.Values{}
	form.Set("account", account)
	form.Set("password", password)
	loginReq, err := http.NewRequestWithContext(ctx, http.MethodPost, SSOBase+"/user/login.html", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	loginReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	loginReq.Header.Set("Origin", "https://sso.scnu.edu.cn")
	loginReq.Header.Set("Referer", SSOBase+"/user/login.html")

	loginHTML, landedURL, err := doRead(client, loginReq)
	if err != nil {
		return err
	}
	if strings.Contains(landedURL, "jwxt.scnu.edu.cn") {
		return m.persistCredentialsAndCookies(account, password)
	}
	if ssoErr := classifySSOError(loginHTML); ssoErr != nil {
		return ssoErr
	}

	// 4. Handle authorization confirmation page (javascript:gotoApp()).
	confirmHTML := loginHTML
	if !strings.Contains(confirmHTML, "gotoApp") {
		entryReq, err := http.NewRequestWithContext(ctx, http.MethodGet, JwxtSSOEntry, nil)
		if err != nil {
			return err
		}
		confirmHTML, _, err = doRead(client, entryReq)
		if err != nil {
			return err
		}
	}
	targetURL := extractGotoAppURL(confirmHTML, JwxtSSOEntry)
	targetReq, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return err
	}
	_, finalURL, err := doRead(client, targetReq)
	if err != nil {
		return err
	}
	if !strings.Contains(finalURL, "jwxt.scnu.edu.cn") {
		return fmt.Errorf("教务 OAuth2 回调未落地（%s），请检查统一认证状态", finalURL)
	}
	return m.persistCredentialsAndCookies(account, password)
}

func (m *Manager) moodleBaseURL() string {
	if strings.TrimSpace(m.moodleBase) != "" {
		return strings.TrimRight(m.moodleBase, "/")
	}
	return MoodleBase
}

func (m *Manager) persistCredentialsAndCookies(account, password string) error {
	if m.vault != nil {
		if err := m.vault.SetStudentID(account); err != nil {
			return err
		}
		if err := m.vault.SetPassword(password); err != nil {
			return err
		}
	}
	m.cookieJar.Flush()
	return nil
}

// EnsureSSOSession visits entryURL and logs into SSO using vaulted credentials if redirected.
func (m *Manager) EnsureSSOSession(ctx context.Context, entryURL string) error {
	m.reloginMu.Lock()
	defer m.reloginMu.Unlock()
	return m.ensureSSOSessionLocked(ctx, entryURL)
}

func (m *Manager) ensureSSOSessionLocked(ctx context.Context, entryURL string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, entryURL, nil)
	if err != nil {
		return err
	}
	htmlBody, landed, err := doRead(m.authClient, req)
	if err != nil {
		return err
	}
	if !onSSOLoginPage(htmlBody, landed) {
		return nil
	}
	if m.vault == nil || !m.vault.HasCredentials() {
		return &SessionExpiredError{Message: "未保存统一认证账号，请重新登录", RequiresUserAction: true}
	}

	form := url.Values{}
	form.Set("account", m.vault.StudentID())
	form.Set("password", m.vault.Password())
	loginReq, err := http.NewRequestWithContext(ctx, http.MethodPost, SSOBase+"/user/login.html", strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	loginReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	loginReq.Header.Set("Origin", "https://sso.scnu.edu.cn")
	loginReq.Header.Set("Referer", landed)

	loginHTML, loginLanded, err := doRead(m.authClient, loginReq)
	if err != nil {
		return err
	}
	if onSSOLoginPage(loginHTML, loginLanded) {
		if ssoErr := classifySSOError(loginHTML); ssoErr != nil {
			return ssoErr
		}
		return errors.New("统一认证登录未成功")
	}
	m.cookieJar.Flush()
	return nil
}

// AuthorizeCode runs an SSO authorization code flow for entryURL and returns the code parameter.
func (m *Manager) AuthorizeCode(ctx context.Context, entryURL string) (string, error) {
	m.reloginMu.Lock()
	defer m.reloginMu.Unlock()

	var trace []string
	defer func() { m.setTrace(trace) }()

	fetch := func(req *http.Request) (string, string, error) {
		resp, err := m.authClient.Do(req)
		if err != nil {
			return "", "", err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return "", "", err
		}
		trace = append(trace, fmt.Sprintf("%s %d %s%s", resp.Request.Method, resp.StatusCode, resp.Request.URL.Host, resp.Request.URL.Path))
		return string(b), resp.Request.URL.String(), nil
	}

	found := func(rawURL string) (string, bool) {
		code := codeOf(rawURL)
		if code == "" {
			return "", false
		}
		if u, err := url.Parse(rawURL); err == nil {
			trace = append(trace, fmt.Sprintf("code 取自 %s%s", u.Host, u.Path))
		}
		return code, true
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, entryURL, nil)
	if err != nil {
		return "", err
	}
	htmlBody, landed, err := fetch(req)
	if err != nil {
		return "", err
	}
	if c, ok := found(landed); ok {
		return c, nil
	}
	if onSSOLoginPage(htmlBody, landed) {
		trace = append(trace, "落在统一认证登录页，用已存账号登录")
		if m.vault == nil || !m.vault.HasCredentials() {
			return "", &SessionExpiredError{Message: "未保存统一认证账号，请重新登录", RequiresUserAction: true}
		}
		form := url.Values{}
		form.Set("account", m.vault.StudentID())
		form.Set("password", m.vault.Password())
		loginReq, err := http.NewRequestWithContext(ctx, http.MethodPost, SSOBase+"/user/login.html", strings.NewReader(form.Encode()))
		if err != nil {
			return "", err
		}
		loginReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		loginReq.Header.Set("Origin", "https://sso.scnu.edu.cn")
		loginReq.Header.Set("Referer", landed)

		loginHTML, loginLanded, err := fetch(loginReq)
		if err != nil {
			return "", err
		}
		if c, ok := found(loginLanded); ok {
			return c, nil
		}
		if onSSOLoginPage(loginHTML, loginLanded) {
			if ssoErr := classifySSOError(loginHTML); ssoErr != nil {
				return "", ssoErr
			}
			return "", errors.New("统一认证登录未成功")
		}
		htmlBody = loginHTML
	}

	hasGotoApp := strings.Contains(htmlBody, "gotoApp")
	target := entryURL
	if hasGotoApp {
		target = extractGotoAppURL(htmlBody, entryURL)
	}
	if u, err := url.Parse(target); err == nil {
		trace = append(trace, fmt.Sprintf("gotoApp=%v 跳转目标 %s%s", hasGotoApp, u.Host, u.Path))
	}
	targetReq, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	_, finalURL, err := fetch(targetReq)
	if err != nil {
		return "", err
	}
	if c, ok := found(finalURL); ok {
		return c, nil
	}
	return "", errors.New("统一认证未返回授权码")
}

// EnsureMoodleSession establishes a Moodle web session via SSO.
func (m *Manager) EnsureMoodleSession(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, MoodleSSOEntry, nil)
	if err != nil {
		return err
	}
	first, _, err := doRead(m.authClient, req)
	if err != nil {
		return err
	}
	if looksLikeLoginPage(first) {
		if err := m.EnsureSSOSession(ctx, MoodleSSOEntry); err != nil {
			return err
		}
		req2, err := http.NewRequestWithContext(ctx, http.MethodGet, MoodleSSOEntry, nil)
		if err != nil {
			return err
		}
		first, _, err = doRead(m.authClient, req2)
		if err != nil {
			return err
		}
	}
	if looksLikeLoginPage(first) {
		return &SessionExpiredError{Message: "统一认证会话已失效，请重新登录", RequiresUserAction: true}
	}
	if strings.Contains(first, "gotoApp") {
		target := extractGotoAppURL(first, MoodleSSOEntry)
		req3, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return err
		}
		if _, _, err := doRead(m.authClient, req3); err != nil {
			return err
		}
	}
	m.cookieJar.Flush()
	return nil
}

// FetchMoodleTokenNonDestructive attempts to obtain a Moodle wstoken solely via
// POST /login/token.php without touching managetoken.php or invalidating tokens
// held by other devices.
func (m *Manager) FetchMoodleTokenNonDestructive(ctx context.Context) (string, error) {
	if m.vault == nil || !m.vault.HasCredentials() {
		return "", &SessionExpiredError{Message: "未保存统一认证账号，请重新登录", RequiresUserAction: true}
	}
	tok := m.tryDirectToken(ctx, m.vault.StudentID(), m.vault.Password())
	if tok == "" {
		return "", errors.New("当前账号不支持免重置获取，请使用手机扫码对齐或手动确认重置")
	}
	if err := m.vault.SetMoodleWsToken(tok); err != nil {
		return "", err
	}
	return tok, nil
}

// ResetMoodleTokenExplicit executes SSO + managetoken.php token reset explicitly
// requested by the user in standalone mode.
func (m *Manager) ResetMoodleTokenExplicit(ctx context.Context) (string, error) {
	return m.resetMoodleTokenViaManagePage(ctx)
}

// ValidateMoodleToken calls core_webservice_get_site_info over HTTPS to verify token validity.
func (m *Manager) ValidateMoodleToken(ctx context.Context, token string) (siteUserID int64, fullName string, err error) {
	tok := strings.TrimSpace(token)
	if len(tok) != 32 || !tokenRegex.MatchString(tok) {
		return 0, "", errors.New("砺儒云密钥格式无效（应为 32 位十六进制字符）")
	}
	q := url.Values{}
	q.Set("wstoken", tok)
	q.Set("moodlewsrestformat", "json")
	q.Set("wsfunction", "core_webservice_get_site_info")

	endpoint := m.moodleBaseURL() + "/webservice/rest/server.php?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Accept", "application/json")
	body, _, err := doRead(m.authClient, req)
	if err != nil {
		return 0, "", err
	}
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || !json.Valid([]byte(trimmed)) {
		return 0, "", errors.New("砺儒云校验响应无效")
	}
	var resp struct {
		Exception string `json:"exception"`
		ErrorCode string `json:"errorcode"`
		Message   string `json:"message"`
		UserID    int64  `json:"userid"`
		FullName  string `json:"fullname"`
	}
	if err := json.Unmarshal([]byte(trimmed), &resp); err != nil {
		return 0, "", errors.New("砺儒云校验响应解析失败")
	}
	if resp.Exception != "" {
		msg := strings.TrimSpace(resp.Message)
		if msg == "" {
			msg = resp.ErrorCode
		}
		return 0, "", fmt.Errorf("砺儒云密钥校验失败: %s", msg)
	}
	if resp.UserID <= 0 {
		return 0, "", errors.New("砺儒云密钥校验失败：未返回有效用户信息")
	}
	return resp.UserID, strings.TrimSpace(resp.FullName), nil
}

// FetchOrResetMoodleToken obtains a valid Moodle wstoken:
// 1. Reuses vaulted token unless forceReset is true.
// 2. Attempts direct login/token.php with service "砺儒小课堂".
// 3. Falls back to SSO session + managetoken.php reset and extracts #copytoclipboardtoken 32-hex token.
func (m *Manager) FetchOrResetMoodleToken(ctx context.Context, forceReset bool) (string, error) {
	if !forceReset && m.vault != nil && m.vault.MoodleWsToken() != "" {
		return m.vault.MoodleWsToken(), nil
	}

	if m.vault != nil && m.vault.HasCredentials() {
		if tok := m.tryDirectToken(ctx, m.vault.StudentID(), m.vault.Password()); tok != "" {
			if err := m.vault.SetMoodleWsToken(tok); err != nil {
				return "", err
			}
			return tok, nil
		}
	}

	return m.resetMoodleTokenViaManagePage(ctx)
}

func (m *Manager) resetMoodleTokenViaManagePage(ctx context.Context) (string, error) {
	if err := m.EnsureMoodleSession(ctx); err != nil {
		return "", err
	}

	manageURL := m.moodleBaseURL() + "/user/managetoken.php"
	manageHTML, err := m.getURL(ctx, manageURL)
	if err != nil {
		return "", err
	}
	if looksLikeLoginPage(manageHTML) {
		if err := m.EnsureMoodleSession(ctx); err != nil {
			return "", err
		}
		manageHTML, err = m.getURL(ctx, manageURL)
		if err != nil {
			return "", err
		}
	}
	if looksLikeLoginPage(manageHTML) {
		return "", errors.New("砺儒云会话建立失败，请重新登录")
	}

	rows := extractTableRows(manageHTML)
	var matchedRaw, matchedText string
	for _, r := range rows {
		if strings.Contains(r.Text, MoodleService) {
			matchedRaw, matchedText = r.Raw, r.Text
			break
		}
	}
	if matchedRaw == "" {
		for _, r := range rows {
			if strings.Contains(strings.ToLower(r.Text), strings.ToLower(MoodleFallbackService)) {
				matchedRaw, matchedText = r.Raw, r.Text
				break
			}
		}
	}
	if matchedRaw == "" {
		return "", fmt.Errorf("安全密钥页未找到「%s」服务行", MoodleService)
	}

	resetURL := extractAnchorHref(matchedRaw, manageURL, func(href, _, _ string) bool {
		return strings.Contains(href, "resetwstoken")
	})

	var tok string
	if resetURL != "" {
		tok, err = m.resetTokenThroughConfirm(ctx, resetURL)
		if err != nil {
			return "", err
		}
	} else {
		tok = tokenRegex.FindString(matchedText)
		if tok == "" {
			return "", errors.New("安全密钥页未提供重置链接，也未显示明文密钥")
		}
	}

	tok = strings.TrimSpace(tok)
	if m.vault != nil {
		if err := m.vault.SetMoodleWsToken(tok); err != nil {
			return "", err
		}
	}
	return tok, nil
}

// SaveMoodleTokenManually validates a 32-hex token and stores it in the vault.
func (m *Manager) SaveMoodleTokenManually(raw string) bool {
	tok := strings.TrimSpace(raw)
	if len(tok) != 32 || !tokenRegex.MatchString(tok) {
		return false
	}
	if m.vault != nil {
		if err := m.vault.SetMoodleWsToken(tok); err != nil {
			return false
		}
	}
	return true
}

// Logout clears cookies and volatile tokens from the vault.
func (m *Manager) Logout() error {
	m.cookieJar.Clear()
	if m.vault != nil {
		_ = m.vault.SetMoodleWsToken("")
		_ = m.vault.SetPassword("")
		_ = m.vault.SetStudentName("")
	}
	return nil
}

func (m *Manager) tryDirectToken(ctx context.Context, account, password string) string {
	if account == "" || password == "" {
		return ""
	}
	form := url.Values{}
	form.Set("username", account)
	form.Set("password", password)
	form.Set("service", MoodleService)

	body, err := m.postForm(ctx, m.moodleBaseURL()+"/login/token.php", form)
	if err != nil {
		return ""
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(body), &obj); err != nil {
		return ""
	}
	tok, _ := obj["token"].(string)
	tok = strings.TrimSpace(tok)
	if len(tok) == 32 && tokenRegex.MatchString(tok) {
		return tok
	}
	return ""
}

func (m *Manager) resetTokenThroughConfirm(ctx context.Context, resetURL string) (string, error) {
	pageHTML, err := m.getURL(ctx, resetURL)
	if err != nil {
		return "", err
	}

	if tokenRegex.FindString(htmlPlainText(pageHTML)) == "" {
		forms := extractForms(pageHTML, resetURL)
		var confirmForm *htmlForm
		for i := range forms {
			f := &forms[i]
			hasKey := false
			for _, field := range f.Fields {
				if field.Key == "confirm" || field.Key == "sesskey" {
					hasKey = true
					break
				}
			}
			if hasKey || strings.Contains(f.Text, "重置") || strings.Contains(f.Text, "继续") || strings.Contains(f.Text, "确定") {
				confirmForm = f
				break
			}
		}

		if confirmForm != nil {
			action := confirmForm.Action
			if action == "" {
				action = resetURL
			}
			vals := url.Values{}
			for _, field := range confirmForm.Fields {
				vals.Add(field.Key, field.Value)
			}
			if confirmForm.Method == "get" {
				sep := "?"
				if strings.Contains(action, "?") {
					sep = "&"
				}
				pageHTML, err = m.getURL(ctx, action+sep+vals.Encode())
			} else {
				pageHTML, err = m.postForm(ctx, action, vals)
			}
			if err != nil {
				return "", err
			}
		} else {
			confirmLink := extractAnchorHref(pageHTML, resetURL, func(href, cls, _ string) bool {
				return strings.Contains(cls, "btn-primary") || strings.Contains(href, "confirm=1")
			})
			if confirmLink != "" {
				pageHTML, err = m.getURL(ctx, confirmLink)
				if err != nil {
					return "", err
				}
			}
		}
	}

	if clip := extractClipboardToken(pageHTML); clip != "" {
		if tok := tokenRegex.FindString(clip); tok != "" {
			return tok, nil
		}
	}
	if tok := tokenRegex.FindString(htmlPlainText(pageHTML)); tok != "" {
		return tok, nil
	}
	return "", errors.New("重置后未能从 #copytoclipboardtoken 提取到 32 位密钥")
}

func (m *Manager) getURL(ctx context.Context, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	body, _, err := doRead(m.authClient, req)
	return body, err
}

func (m *Manager) postForm(ctx context.Context, rawURL string, vals url.Values) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(vals.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", m.moodleBaseURL())
	req.Header.Set("Referer", rawURL)
	body, _, err := doRead(m.authClient, req)
	return body, err
}

func doRead(client *http.Client, req *http.Request) (string, string, error) {
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return string(b), resp.Request.URL.String(), fmt.Errorf("请求失败 HTTP %d", resp.StatusCode)
	}
	return string(b), resp.Request.URL.String(), nil
}

func classifySSOError(loginHTML string) error {
	switch {
	case strings.Contains(loginHTML, "rancode") || strings.Contains(loginHTML, "验证码"):
		return &SessionExpiredError{
			Message:            "登录失败次数过多，统一认证要求输入验证码，请先在浏览器完成一次登录",
			RequiresUserAction: true,
		}
	case strings.Contains(loginHTML, "密码错误") || strings.Contains(loginHTML, "账号或密码") || strings.Contains(loginHTML, "用户名或密码"):
		return &SessionExpiredError{
			Message:            "统一身份认证账号或密码错误",
			RequiresUserAction: true,
		}
	case strings.Contains(loginHTML, "用户不存在") || strings.Contains(loginHTML, "账号不存在"):
		return &SessionExpiredError{
			Message:            "统一身份认证账号不存在",
			RequiresUserAction: true,
		}
	default:
		return nil
	}
}

func looksLikeLoginPage(body string) bool {
	return strings.Contains(body, "login_slogin") ||
		strings.Contains(body, "/AccountService/user/login.html") ||
		strings.Contains(body, `name="account"`) ||
		strings.Contains(body, `name='account'`)
}

func onSSOLoginPage(htmlBody, landedURL string) bool {
	return strings.Contains(landedURL, "AccountService/user/login") ||
		strings.Contains(htmlBody, `name="account"`) ||
		strings.Contains(htmlBody, `name='account'`)
}

func codeOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	if strings.EqualFold(u.Hostname(), "sso.scnu.edu.cn") {
		return ""
	}
	return strings.TrimSpace(u.Query().Get("code"))
}

func extractGotoAppURL(htmlBody, fallback string) string {
	source := htmlBody
	if m := gotoAppFuncRe.FindStringSubmatch(htmlBody); len(m) >= 2 {
		source = m[1]
	}
	var raw string
	for _, re := range gotoCandRes {
		if m := re.FindStringSubmatch(source); len(m) >= 2 && strings.TrimSpace(m[1]) != "" {
			raw = strings.TrimSpace(m[1])
			break
		}
	}
	if raw == "" {
		return fallback
	}
	switch {
	case strings.HasPrefix(raw, "https://"):
		return raw
	case strings.HasPrefix(raw, "http://"):
		return upgradeToHTTPS(raw)
	case strings.HasPrefix(raw, "//"):
		return "https:" + raw
	case strings.HasPrefix(raw, "/"):
		return "https://sso.scnu.edu.cn" + raw
	default:
		return SSOBase + "/" + raw
	}
}

// RedactLog masks sensitive query parameters, headers, and 32-hex tokens in log messages.
func RedactLog(s string, extraSecrets ...string) string {
	if s == "" {
		return ""
	}
	out := redactParamRe.ReplaceAllString(s, `${1}[REDACTED]`)
	out = redactHeaderRe.ReplaceAllString(out, `${1}[REDACTED]`)
	out = tokenRegex.ReplaceAllString(out, "[TOKEN]")
	for _, sec := range extraSecrets {
		if sec != "" && len(sec) >= 3 {
			out = strings.ReplaceAll(out, sec, "[REDACTED]")
		}
	}
	return out
}

const defaultBrowserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// httpsOnlyTransport rejects any plaintext HTTP request and sets a standard browser User-Agent
// because sso.scnu.edu.cn WAF returns HTTP 403 to Go's default Go-http-client User-Agent.
type httpsOnlyTransport struct {
	base http.RoundTripper
}

func (t *httpsOnlyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL == nil || !strings.EqualFold(req.URL.Scheme, "https") {
		return nil, fmt.Errorf("session: refusing non-HTTPS request to %v", req.URL)
	}
	if req.Header.Get("User-Agent") == "" {
		req = req.Clone(req.Context())
		req.Header.Set("User-Agent", defaultBrowserUA)
	}
	return t.base.RoundTrip(req)
}

// silentReLoginTransport detects expired 2-hour JWXT sessions and performs one silent SSO renewal.
type silentReLoginTransport struct {
	mgr  *Manager
	base http.RoundTripper
}

func (t *silentReLoginTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Snapshot body bytes if we might need to replay once after silent renewal.
	var bodyBytes []byte
	if req.Body != nil && req.Header.Get(headerRelogin) == "" {
		var err error
		bodyBytes, err = io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err != nil {
			return nil, err
		}
		req.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		req.ContentLength = int64(len(bodyBytes))
	}

	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	if req.Header.Get(headerRelogin) != "" || t.mgr.vault == nil || !t.mgr.vault.HasCredentials() {
		return resp, nil
	}

	landed := ""
	if resp.Request != nil && resp.Request.URL != nil {
		landed = resp.Request.URL.String()
	}
	expired := resp.StatusCode == http.StatusUnauthorized ||
		strings.Contains(landed, "login_slogin.html") ||
		strings.Contains(landed, "AccountService/user/login.html") ||
		strings.Contains(landed, "AccountService/openapi/auth.html")

	if !expired {
		peek, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
		resp.Body = struct {
			io.Reader
			io.Closer
		}{
			Reader: io.MultiReader(bytes.NewReader(peek), resp.Body),
			Closer: resp.Body,
		}
		s := string(peek)
		if strings.Contains(s, "login_slogin") ||
			strings.Contains(s, "AccountService/user/login.html") ||
			strings.Contains(s, "AccountService/openapi/auth.html") ||
			strings.Contains(s, "gotoApp") {
			expired = true
		}
	}

	if !expired {
		return resp, nil
	}

	_ = resp.Body.Close()

	if err := t.mgr.LoginJwxtViaSSO(req.Context(), t.mgr.vault.StudentID(), t.mgr.vault.Password(), true); err != nil {
		var se *SessionExpiredError
		if errors.As(err, &se) && se.RequiresUserAction {
			return nil, se
		}
		if IsUserActionRequired(err.Error()) {
			return nil, &SessionExpiredError{Message: err.Error(), RequiresUserAction: true}
		}
		return nil, fmt.Errorf("会话续期失败: %w", err)
	}

	retry := req.Clone(req.Context())
	retry.Header.Set(headerRelogin, "1")
	if bodyBytes != nil {
		retry.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		retry.ContentLength = int64(len(bodyBytes))
	}
	return t.base.RoundTrip(retry)
}
