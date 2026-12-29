package session

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/vault"
)

func TestCookieJarDomainPersistenceAndExpiry(t *testing.T) {
	snapshot := ""
	jar := NewMultiDomainCookieJar(
		func() string { return snapshot },
		func(s string) { snapshot = s },
		0,
	)

	uJWXT, _ := url.Parse("https://jwxt.scnu.edu.cn/kbcx/test")
	jar.SetCookies(uJWXT, []*http.Cookie{
		{Name: "JSESSIONID", Value: "abc123", Path: "/", HttpOnly: true, Secure: true, MaxAge: 3600},
		{Name: "OLD", Value: "gone", Path: "/", Expires: time.Now().Add(-time.Hour)},
		{Name: "SHARED", Value: "val", Domain: ".scnu.edu.cn", Path: "/", MaxAge: 3600},
	})

	if !jar.HasSession("jwxt.scnu.edu.cn") {
		t.Fatal("expected jwxt session")
	}
	if !jar.HasSession("moodle.scnu.edu.cn") {
		t.Fatal("expected domain cookie .scnu.edu.cn to match moodle subdomain")
	}

	// Reconstruct from persisted snapshot.
	jar2 := NewMultiDomainCookieJar(
		func() string { return snapshot },
		func(s string) { snapshot = s },
		0,
	)
	cookies := jar2.Cookies(uJWXT)
	if len(cookies) != 2 {
		t.Fatalf("expected 2 restored cookies, got %d: %+v", len(cookies), cookies)
	}

	uHTTP, _ := url.Parse("http://jwxt.scnu.edu.cn/kbcx/test")
	for _, c := range jar2.Cookies(uHTTP) {
		if c.Name == "JSESSIONID" {
			t.Fatal("secure cookie must not be sent over plain http")
		}
	}

	jar2.Clear()
	if jar2.HasSession("jwxt.scnu.edu.cn") || snapshot != "" {
		t.Fatal("expected jar cleared")
	}
}

func TestHTTPSOnlyEnforcement(t *testing.T) {
	mgr := NewManager(nil)
	req, _ := http.NewRequest(http.MethodGet, "http://jwxt.scnu.edu.cn/", nil)
	if _, err := mgr.AuthClient().Do(req); err == nil {
		t.Fatal("expected plaintext HTTP request to be refused")
	}
}

func TestRedactLog(t *testing.T) {
	raw := "POST https://moodle.scnu.edu.cn/webservice?wstoken=0123456789abcdef0123456789abcdef&password=MySecretPass&code=xyz\nAuthorization: Bearer secret123\nuser=20240001"
	got := RedactLog(raw, "20240001", "MySecretPass")
	for _, leak := range []string{"0123456789abcdef0123456789abcdef", "MySecretPass", "xyz", "secret123", "20240001"} {
		if strings.Contains(got, leak) {
			t.Fatalf("RedactLog leaked %q in %q", leak, got)
		}
	}
}

func TestExtractGotoAppAndHelpers(t *testing.T) {
	html := `<script>function gotoApp() { window.location.href = "/AccountService/openapi/authorize?client_id=123"; }</script>`
	got := extractGotoAppURL(html, JwxtSSOEntry)
	if got != "https://sso.scnu.edu.cn/AccountService/openapi/authorize?client_id=123" {
		t.Fatalf("extractGotoAppURL = %q", got)
	}
	if !IsUserActionRequired("登录失败次数过多，需要验证码") {
		t.Fatal("expected captcha to require user action")
	}
	if IsUserActionRequired("timeout") {
		t.Fatal("timeout should not require user action")
	}
	mgr := NewManager(nil)
	if mgr.SaveMoodleTokenManually("too-short") {
		t.Fatal("expected short token rejected")
	}
	if !mgr.SaveMoodleTokenManually("0123456789abcdef0123456789abcdef") {
		t.Fatal("expected valid 32-hex token accepted")
	}
}

func TestFetchMoodleTokenNonDestructiveAndValidate(t *testing.T) {
	const tok = "0123456789abcdef0123456789abcdef"
	var manageTouched bool
	var allowDirect bool

	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/login/token.php":
			if allowDirect {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"token":"` + tok + `"}`))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"error":"invalidlogin"}`))
		case "/user/managetoken.php":
			manageTouched = true
			w.WriteHeader(http.StatusOK)
		case "/webservice/rest/server.php":
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("wstoken") == tok && r.URL.Query().Get("wsfunction") == "core_webservice_get_site_info" {
				_, _ = w.Write([]byte(`{"userid":42,"fullname":"郭鸿桢"}`))
				return
			}
			_, _ = w.Write([]byte(`{"exception":"moodle_exception","errorcode":"invalidtoken","message":"Invalid token"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer ts.Close()

	v, err := vault.Open(t.TempDir())
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	_ = v.SetStudentID("20240001")
	_ = v.SetPassword("secret-pass")

	mgr := NewManager(v)
	mgr.moodleBase = ts.URL
	mgr.authClient = ts.Client()

	// SSO-only rejection must NOT touch managetoken.php
	if _, err := mgr.FetchMoodleTokenNonDestructive(context.Background()); err == nil {
		t.Fatal("expected error when direct token login rejected")
	}
	if manageTouched {
		t.Fatal("FetchMoodleTokenNonDestructive must never touch managetoken.php")
	}

	// Direct token success saves into vault
	allowDirect = true
	gotTok, err := mgr.FetchMoodleTokenNonDestructive(context.Background())
	if err != nil || gotTok != tok || v.MoodleWsToken() != tok {
		t.Fatalf("FetchMoodleTokenNonDestructive = (%q, %v), vault=%q", gotTok, err, v.MoodleWsToken())
	}

	// ValidateMoodleToken valid
	uid, name, err := mgr.ValidateMoodleToken(context.Background(), tok)
	if err != nil || uid != 42 || name != "郭鸿桢" {
		t.Fatalf("ValidateMoodleToken valid = (%d, %q, %v)", uid, name, err)
	}

	// ValidateMoodleToken invalid
	if _, _, err := mgr.ValidateMoodleToken(context.Background(), "ffffffffffffffffffffffffffffffff"); err == nil {
		t.Fatal("expected invalid token rejected by ValidateMoodleToken")
	}
	if _, _, err := mgr.ValidateMoodleToken(context.Background(), "short"); err == nil {
		t.Fatal("expected malformed token rejected by ValidateMoodleToken")
	}
}
