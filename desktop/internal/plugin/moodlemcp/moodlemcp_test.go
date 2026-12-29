package moodlemcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/mcp"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
)

type testVault struct {
	mu   sync.RWMutex
	data map[string][]byte
}

func newTestVault() *testVault { return &testVault{data: make(map[string][]byte)} }
func (v *testVault) Get(k string) ([]byte, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	b, ok := v.data[k]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte(nil), b...), nil
}
func (v *testVault) Set(k string, val []byte) error {
	v.mu.Lock()
	v.data[k] = append([]byte(nil), val...)
	v.mu.Unlock()
	return nil
}
func (v *testVault) Delete(k string) error {
	v.mu.Lock()
	delete(v.data, k)
	v.mu.Unlock()
	return nil
}
func (v *testVault) Has(k string) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	_, ok := v.data[k]
	return ok
}

type testKV struct {
	mu    sync.RWMutex
	kv    map[string]string
	audit []plugin.AuditEntry
}

func newTestKV() *testKV { return &testKV{kv: make(map[string]string)} }
func (m *testKV) GetPluginKV(_ context.Context, pid, key string) (string, bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.kv[pid+":"+key]
	return v, ok, nil
}
func (m *testKV) SetPluginKV(_ context.Context, pid, key, val string) error {
	m.mu.Lock()
	m.kv[pid+":"+key] = val
	m.mu.Unlock()
	return nil
}
func (m *testKV) AppendAudit(_ context.Context, entry plugin.AuditEntry) error {
	m.mu.Lock()
	m.audit = append(m.audit, entry)
	m.mu.Unlock()
	return nil
}
func (m *testKV) ListAudit(_ context.Context, pid string, limit int) ([]plugin.AuditEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []plugin.AuditEntry
	for _, e := range m.audit {
		if e.PluginID == pid {
			out = append(out, e)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out, nil
}
func (m *testKV) ClearAudit(_ context.Context, pid string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.audit = nil
	return nil
}

type testHost struct {
	vault         *testVault
	kv            *testKV
	paths         plugin.Paths
	logBuf        bytes.Buffer
	mu            sync.Mutex
	notifications []plugin.NotifyRequest
	events        []plugin.Event
}

func newTestHost(t *testing.T) *testHost {
	t.Helper()
	dir := t.TempDir()
	return &testHost{
		vault: newTestVault(),
		kv:    newTestKV(),
		paths: plugin.Paths{
			UserData:  filepath.Join(dir, "userdata"),
			Downloads: filepath.Join(dir, "downloads"),
			Logs:      filepath.Join(dir, "logs"),
		},
	}
}
func (h *testHost) Vault() plugin.Vault { return h.vault }
func (h *testHost) KV() plugin.KVStore  { return h.kv }
func (h *testHost) Paths() plugin.Paths { return h.paths }
func (h *testHost) Notify(n plugin.NotifyRequest) {
	h.mu.Lock()
	h.notifications = append(h.notifications, n)
	h.mu.Unlock()
}
func (h *testHost) Toast(string) {}
func (h *testHost) Log() *slog.Logger {
	return slog.New(slog.NewTextHandler(&h.logBuf, nil))
}
func (h *testHost) Emit(ev plugin.Event) {
	h.mu.Lock()
	h.events = append(h.events, ev)
	h.mu.Unlock()
}

const mockToken = "0123456789abcdef0123456789abcdef"

type mockMoodle struct {
	mu               sync.Mutex
	server           *httptest.Server
	siteInfoCalls    int
	wsCalls          []string
	ajaxCalls        []string
	draftText        string
	draftFiles       []string
	submitted        bool
	removed          bool
	sentMessages     int
	forumPosts       int
	markedRead       []string
	disableWSWrites  bool
	ssoMode          string // "" ok | "captcha" | "wrongpass"
	requireSSOLogin  bool
	loggedInSSOCookie bool
	now              time.Time
}

func newMockMoodle(t *testing.T) *mockMoodle {
	t.Helper()
	m := &mockMoodle{
		draftText:  "initial draft",
		draftFiles: []string{"report.pdf"},
		now:        time.Unix(1760000000, 0),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/webservice/rest/server.php", m.handleWS)
	mux.HandleFunc("/webservice/upload.php", m.handleUploadWS)
	mux.HandleFunc("/webservice/pluginfile.php/", m.handleDownload)
	mux.HandleFunc("/pluginfile.php/", m.handleDownload)
	mux.HandleFunc("/AccountService/openapi/auth.html", m.handleSSOAuth)
	mux.HandleFunc("/AccountService/user/login.html", m.handleSSOLogin)
	mux.HandleFunc("/auth/sso/login.php", m.handleSSOCallback)
	mux.HandleFunc("/my/", m.handleMy)
	mux.HandleFunc("/lib/ajax/service.php", m.handleAJAX)
	mux.HandleFunc("/repository/repository_ajax.php", m.handleUploadSSO)
	m.server = httptest.NewServer(mux)
	t.Cleanup(m.server.Close)
	return m
}

func (m *mockMoodle) handleWS(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	fn := r.FormValue("wsfunction")
	w.Header().Set("Content-Type", "application/json")

	m.mu.Lock()
	m.wsCalls = append(m.wsCalls, fn)
	disableWrites := m.disableWSWrites
	due := m.now.Add(24 * time.Hour).Unix()
	draftText := m.draftText
	draftFiles := append([]string(nil), m.draftFiles...)
	m.mu.Unlock()

	if r.FormValue("wstoken") != mockToken {
		_, _ = w.Write([]byte(`{"exception":"moodle_exception","errorcode":"invalidtoken","message":"Invalid token"}`))
		return
	}

	switch fn {
	case "core_webservice_get_site_info":
		m.mu.Lock()
		m.siteInfoCalls++
		m.mu.Unlock()
		fns := []string{
			"core_webservice_get_site_info",
			"core_course_get_enrolled_courses_by_timeline_classification",
			"core_enrol_get_users_courses",
			"core_course_get_contents",
			"mod_assign_get_assignments",
			"mod_assign_get_submission_status",
			"mod_quiz_get_quizzes_by_courses",
			"mod_quiz_get_user_attempts",
			"mod_forum_get_forums_by_courses",
			"mod_forum_get_forum_discussions",
			"mod_forum_get_discussion_posts",
			"core_message_get_conversations",
			"core_message_get_conversation_messages",
			"core_calendar_get_action_events_by_timesort",
			"core_grades_get_grades",
			"core_message_mark_message_read",
		}
		if !disableWrites {
			fns = append(fns,
				"mod_assign_save_submission",
				"mod_assign_submit_for_grading",
				"mod_assign_remove_submission",
				"core_message_send_instant_messages",
				"mod_forum_add_discussion_post",
				"mod_forum_add_discussion",
			)
		}
		var fnObjs []map[string]string
		for _, n := range fns {
			fnObjs = append(fnObjs, map[string]string{"name": n})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"sitename":              "SCNU Moodle Test",
			"release":               "4.1",
			"userid":                42,
			"fullname":              "测试同学",
			"usermaxuploadfilesize": 10 * 1024 * 1024,
			"userquota":             100 * 1024 * 1024,
			"usercanmanageownfiles": !disableWrites,
			"functions":             fnObjs,
		})
	case "core_course_get_enrolled_courses_by_timeline_classification":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"courses": []map[string]any{
				{"id": 101, "fullname": "数据结构", "shortname": "DS", "startdate": m.now.Add(-7 * 24 * time.Hour).Unix(), "enddate": 0, "hidden": false},
			},
		})
	case "core_course_get_contents":
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{
				"id":      1,
				"name":    "第一章",
				"summary": "<p>绪论 <b>重点</b></p>",
				"modules": []map[string]any{
					{
						"id":       11,
						"modname":  "resource",
						"instance": 21,
						"name":     "课件1",
						"url":      m.server.URL + "/mod/resource/view.php?id=11&token=" + mockToken,
						"visible":  1,
						"contents": []map[string]any{
							{
								"type":     "file",
								"filename": "ch1.pdf",
								"filepath": "/",
								"filesize": 1024,
								"mimetype": "application/pdf",
								"fileurl":  m.server.URL + "/pluginfile.php/1/mod_resource/content/0/ch1.pdf?token=" + mockToken,
							},
						},
					},
				},
			},
		})
	case "mod_assign_get_assignments":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"courses": []map[string]any{
				{
					"id":       101,
					"fullname": "数据结构",
					"assignments": []map[string]any{
						{
							"id":                         501,
							"cmid":                       51,
							"name":                       "实验1",
							"intro":                      "<p>提交报告</p>",
							"duedate":                    due,
							"cutoffdate":                 due + 3600,
							"requiresubmissionstatement": 1,
						},
					},
				},
			},
		})
	case "mod_assign_get_submission_status":
		var files []map[string]any
		for _, fn := range draftFiles {
			files = append(files, map[string]any{"filename": fn})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"lastattempt": map[string]any{
				"gradingstatus": "notgraded",
				"submission": map[string]any{
					"status": "draft",
					"plugins": []map[string]any{
						{"type": "onlinetext", "editorfields": []map[string]any{{"text": draftText}}},
						{"type": "file", "fileareas": []map[string]any{{"files": files}}},
					},
				},
			},
			"feedback": map[string]any{
				"gradefordisplay": "95",
				"feedbacktext":    "<p>很好</p>",
			},
		})
	case "mod_quiz_get_quizzes_by_courses":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"quizzes": []map[string]any{
				{"id": 601, "course": 101, "coursemodule": 61, "name": "随堂测验1", "timeclose": due},
			},
		})
	case "mod_quiz_get_user_attempts":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"attempts": []map[string]any{
				{"id": 701, "attempt": 1, "state": "finished", "sumgrades": 9.5},
			},
		})
	case "mod_forum_get_forums_by_courses":
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": 801, "course": 101, "type": "news", "name": "课程公告"},
		})
	case "mod_forum_get_forum_discussions":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"discussions": []map[string]any{
				{"id": 901, "discussion": 901, "name": "调课通知", "userfullname": "张老师", "created": m.now.Unix(), "message": "<p>周五停课</p>"},
			},
		})
	case "mod_forum_get_discussion_posts":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"posts": []map[string]any{
				{"id": 1001, "parentid": 0, "userid": 2, "userfullname": "张老师", "subject": "调课通知", "message": "<p>周五停课</p>"},
			},
		})
	case "core_message_get_conversations":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"conversations": []map[string]any{
				{"id": 1101, "name": "助教", "type": 1, "unreadcount": 1, "messages": []map[string]any{{"text": "<p>请查收</p>"}}},
			},
		})
	case "core_message_get_conversation_messages":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"messages": []map[string]any{
				{"id": 1201, "useridfrom": 5, "userfromfullname": "助教", "text": "收到"},
			},
		})
	case "core_calendar_get_action_events_by_timesort":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"events": []map[string]any{
				{"id": 1301, "name": "实验答辩", "timestart": due + 1800, "course": map[string]any{"id": 101}},
			},
		})
	case "core_grades_get_grades":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"items": []map[string]any{
				{"name": "实验1", "grades": []map[string]any{{"str_grade": "95"}}},
			},
		})
	case "mod_assign_save_submission":
		if disableWrites {
			_, _ = w.Write([]byte(`{"exception":"webservice_access_exception","errorcode":"accessexception","message":"Access control exception"}`))
			return
		}
		m.mu.Lock()
		if txt := r.FormValue("plugindata[onlinetext_editor][text]"); txt != "" {
			m.draftText = txt
		}
		m.mu.Unlock()
		_, _ = w.Write([]byte(`[]`))
	case "mod_assign_submit_for_grading":
		if disableWrites {
			_, _ = w.Write([]byte(`{"exception":"webservice_access_exception","errorcode":"accessexception","message":"Access control exception"}`))
			return
		}
		m.mu.Lock()
		m.submitted = true
		m.mu.Unlock()
		_, _ = w.Write([]byte(`[]`))
	case "mod_assign_remove_submission":
		m.mu.Lock()
		m.removed = true
		m.mu.Unlock()
		_, _ = w.Write([]byte(`[]`))
	case "core_message_send_instant_messages":
		m.mu.Lock()
		m.sentMessages++
		m.mu.Unlock()
		_, _ = w.Write([]byte(`[{"msgid":999}]`))
	case "mod_forum_add_discussion_post", "mod_forum_add_discussion":
		m.mu.Lock()
		m.forumPosts++
		m.mu.Unlock()
		_, _ = w.Write([]byte(`{"postid":888,"discussionid":901}`))
	case "core_message_mark_message_read":
		m.mu.Lock()
		m.markedRead = append(m.markedRead, r.FormValue("messageid"))
		m.mu.Unlock()
		_, _ = w.Write([]byte(`{"messageid":1,"warnings":[]}`))
	default:
		_, _ = w.Write([]byte(`{"exception":"dml_missing_record_exception","errorcode":"invalidfunction","message":"unknown function"}`))
	}
}

func (m *mockMoodle) handleUploadWS(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode([]map[string]any{
		{"itemid": 7777, "filename": r.FormValue("filename")},
	})
}

func (m *mockMoodle) handleDownload(w http.ResponseWriter, r *http.Request) {
	if !strings.Contains(r.URL.RawQuery, "token="+mockToken) {
		http.Error(w, "unauthorized", 401)
		return
	}
	_, _ = w.Write([]byte("PDF-CONTENT-DATA"))
}

func (m *mockMoodle) handleSSOAuth(w http.ResponseWriter, r *http.Request) {
	_, _ = w.Write([]byte(`<html><form action="/AccountService/user/login.html"><input name="account"><input name="password"></form></html>`))
}

func (m *mockMoodle) handleSSOLogin(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	switch m.ssoMode {
	case "captcha":
		_, _ = w.Write([]byte(`<html>请输入验证码 rancode</html>`))
		return
	case "wrongpass":
		_, _ = w.Write([]byte(`<html>账号或密码错误</html>`))
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "MoodleSession", Value: "sso-ok-cookie", Path: "/"})
	m.mu.Lock()
	m.loggedInSSOCookie = true
	m.mu.Unlock()
	_, _ = w.Write([]byte(fmt.Sprintf(`<script>function gotoApp(){location.href="%s/auth/sso/login.php?code=abc123";}</script>`, m.server.URL)))
}

func (m *mockMoodle) handleSSOCallback(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: "MoodleSession", Value: "moodle-sess-123", Path: "/"})
	http.Redirect(w, r, m.server.URL+"/my/", http.StatusFound)
}

func (m *mockMoodle) handleMy(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	ok := m.loggedInSSOCookie
	m.mu.Unlock()
	if !ok {
		_, _ = w.Write([]byte(`<html><input name="account"></html>`))
		return
	}
	_, _ = w.Write([]byte(`<html><script>M.cfg = {"sesskey":"SESSKEY999"};</script></html>`))
}

func (m *mockMoodle) handleAJAX(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("sesskey") != "SESSKEY999" {
		_, _ = w.Write([]byte(`[{"error":true,"exception":{"errorcode":"servicerequireslogin","message":"login required"}}]`))
		return
	}
	body, _ := io.ReadAll(r.Body)
	var reqs []struct {
		MethodName string         `json:"methodname"`
		Args       map[string]any `json:"args"`
	}
	_ = json.Unmarshal(body, &reqs)
	if len(reqs) == 0 {
		http.Error(w, "empty", 400)
		return
	}
	fn := reqs[0].MethodName
	m.mu.Lock()
	m.ajaxCalls = append(m.ajaxCalls, fn)
	switch fn {
	case "mod_assign_save_submission":
		if pd, ok := reqs[0].Args["plugindata"].(map[string]any); ok {
			if ed, ok := pd["onlinetext_editor"].(map[string]any); ok {
				if txt, ok := ed["text"].(string); ok {
					m.draftText = txt
				}
			}
		}
	case "mod_assign_submit_for_grading":
		m.submitted = true
	}
	m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`[{"error":false,"data":[]}]`))
}

func (m *mockMoodle) handleUploadSSO(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if r.FormValue("sesskey") != "SESSKEY999" {
		_, _ = w.Write([]byte(`{"error":"invalid sesskey","errorcode":"invalidsesskey"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"itemid": 8888, "file": r.FormValue("filename")})
}

func callTool(t *testing.T, srv *mcp.Server, name string, args any) map[string]any {
	t.Helper()
	argsJSON, _ := json.Marshal(args)
	req, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      name,
			"arguments": json.RawMessage(argsJSON),
		},
	})
	respBytes, _ := srv.HandleMessage(context.Background(), req)
	var rpcResp struct {
		Result mcp.CallToolResult `json:"result"`
		Error  *mcp.RPCError      `json:"error"`
	}
	if err := json.Unmarshal(respBytes, &rpcResp); err != nil {
		t.Fatalf("decode rpcResp for %s: %v (%s)", name, err, respBytes)
	}
	if rpcResp.Error != nil {
		t.Fatalf("unexpected RPC error for %s: %v", name, rpcResp.Error)
	}
	var env map[string]any
	if err := json.Unmarshal([]byte(rpcResp.Result.Content[0].Text), &env); err != nil {
		t.Fatalf("decode envelope for %s: %v (%s)", name, err, rpcResp.Result.Content[0].Text)
	}
	return env
}

func listToolNames(t *testing.T, srv *mcp.Server) map[string]bool {
	t.Helper()
	respBytes, _ := srv.HandleMessage(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	var listResp struct {
		Result mcp.ListToolsResult `json:"result"`
	}
	if err := json.Unmarshal(respBytes, &listResp); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	out := make(map[string]bool)
	for _, td := range listResp.Result.Tools {
		out[td.Name] = true
	}
	return out
}

func setupPlugin(t *testing.T, m *mockMoodle) (*MoodleMCPPlugin, *testHost, *mcp.Server) {
	t.Helper()
	host := newTestHost(t)
	_ = host.Vault().Set(vaultKeyToken, []byte(mockToken))
	_ = host.Vault().Set(vaultKeyUser, []byte("20240001"))
	_ = host.Vault().Set(vaultKeyPass, []byte("super-secret-pass"))

	p := NewWithOptions(ClientOptions{
		MoodleBase:               m.server.URL,
		SSOBase:                  m.server.URL + "/AccountService",
		AllowInsecureHTTPForTest: true,
		Now:                      func() time.Time { return m.now },
	})
	if err := p.Start(context.Background(), host); err != nil {
		t.Fatalf("plugin start: %v", err)
	}
	return p, host, p.NewMCPServer()
}

func TestReadOnlyModeFiltersWriteTools(t *testing.T) {
	m := newMockMoodle(t)
	p, _, srv := setupPlugin(t, m)
	defer p.Stop(context.Background())

	names := listToolNames(t, srv)
	if !names["moodle_site_info"] || !names["moodle_assignments"] || !names["moodle_download_file"] {
		t.Fatalf("expected read tools exposed, got %v", names)
	}
	for _, wt := range []string{"moodle_draft_upload", "moodle_assignment_submit", "moodle_message_send", "moodle_forum_reply", "moodle_mark_read"} {
		if names[wt] {
			t.Fatalf("read-only mode must hide %s", wt)
		}
	}

	// Direct call to write tool must be rejected.
	env := callTool(t, srv, "moodle_assignment_submit", map[string]any{"assignid": 501})
	if asBool(env["ok"]) || env["error"].(map[string]any)["code"] != ErrCodeReadOnlyMode {
		t.Fatalf("expected read_only_mode rejection, got %v", env)
	}
}

func TestAllReadToolsAndCaching(t *testing.T) {
	m := newMockMoodle(t)
	p, host, srv := setupPlugin(t, m)
	defer p.Stop(context.Background())

	// Second site_info should hit 10-min KV cache.
	env := callTool(t, srv, "moodle_site_info", map[string]any{})
	if !asBool(env["ok"]) || !asBool(env["meta"].(map[string]any)["cached"]) {
		t.Fatalf("expected cached site_info, got %v", env)
	}
	if m.siteInfoCalls != 1 {
		t.Fatalf("expected 1 site_info call, got %d", m.siteInfoCalls)
	}

	checks := []struct {
		name string
		args any
	}{
		{"moodle_list_courses", map[string]any{}},
		{"moodle_course_contents", map[string]any{"courseid": 101}},
		{"moodle_assignments", map[string]any{}},
		{"moodle_assignment_detail", map[string]any{"assignid": 501}},
		{"moodle_quizzes", map[string]any{}},
		{"moodle_quiz_attempts", map[string]any{"quizid": 601}},
		{"moodle_announcements", map[string]any{}},
		{"moodle_forum_discussions", map[string]any{"forumid": 801}},
		{"moodle_forum_posts", map[string]any{"discussionid": 901}},
		{"moodle_messages", map[string]any{}},
		{"moodle_messages", map[string]any{"conversationid": 1101}},
		{"moodle_upcoming", map[string]any{"days": 7}},
		{"moodle_calendar_events", map[string]any{}},
		{"moodle_grades", map[string]any{"courseid": 101}},
	}
	for _, tc := range checks {
		res := callTool(t, srv, tc.name, tc.args)
		if !asBool(res["ok"]) {
			t.Fatalf("tool %s failed: %v", tc.name, res)
		}
		raw, _ := json.Marshal(res)
		if strings.Contains(string(raw), mockToken) {
			t.Fatalf("tool %s leaked raw token in output!", tc.name)
		}
	}

	// Verify download file & security checks.
	dlEnv := callTool(t, srv, "moodle_download_file", map[string]any{
		"fileurl": m.server.URL + "/pluginfile.php/1/mod_resource/content/0/ch1.pdf",
		"course":  "数据结构",
		"save_as": "ch1.pdf",
	})
	if !asBool(dlEnv["ok"]) {
		t.Fatalf("download failed: %v", dlEnv)
	}
	dlData := dlEnv["data"].(map[string]any)
	if dlData["sha256"] != SHA256Hex([]byte("PDF-CONTENT-DATA")) {
		t.Fatalf("unexpected download sha256: %v", dlData)
	}
	badURL := callTool(t, srv, "moodle_download_file", map[string]any{"fileurl": "https://evil.example.com/pluginfile.php/a.pdf"})
	if asBool(badURL["ok"]) {
		t.Fatalf("expected evil host rejected")
	}
	badTrav := callTool(t, srv, "moodle_download_file", map[string]any{
		"fileurl": m.server.URL + "/pluginfile.php/1/a.pdf",
		"save_as": "../../escape.pdf",
	})
	if asBool(badTrav["ok"]) {
		t.Fatalf("expected traversal rejected")
	}

	// Verify audit logs contain zero secrets.
	audits, _ := host.KV().ListAudit(context.Background(), PluginID, 50)
	if len(audits) < len(checks) {
		t.Fatalf("expected audit entries recorded, got %d", len(audits))
	}
	for _, a := range audits {
		if len(a.ArgsDigest) != 12 {
			t.Fatalf("expected 12-char args digest, got %q", a.ArgsDigest)
		}
	}
	if strings.Contains(host.logBuf.String(), mockToken) || strings.Contains(host.logBuf.String(), "super-secret-pass") {
		t.Fatal("secret leaked to logger!")
	}
}

func TestWriteFlowConfirmReplayDriftAndRateLimit(t *testing.T) {
	m := newMockMoodle(t)
	p, _, srv := setupPlugin(t, m)
	defer p.Stop(context.Background())

	if err := p.Configure(map[string]any{"write_mode": WriteModeConfirm}); err != nil {
		t.Fatal(err)
	}
	names := listToolNames(t, srv)
	if len(names) != 22 {
		t.Fatalf("expected all 22 tools visible in confirm mode, got %d: %v", len(names), names)
	}

	// Reject dangerous extension upload.
	badExt := callTool(t, srv, "moodle_draft_upload", map[string]any{
		"filename":       "malware.exe",
		"content_base64": base64.StdEncoding.EncodeToString([]byte("MZ")),
	})
	if asBool(badExt["ok"]) {
		t.Fatalf("expected .exe blocked")
	}

	// Reject local_path outside authorized directory.
	badPath := callTool(t, srv, "moodle_draft_upload", map[string]any{
		"filename":   "note.txt",
		"local_path": filepath.Join(t.TempDir(), "outside.txt"),
	})
	if asBool(badPath["ok"]) {
		t.Fatalf("expected outside local_path blocked")
	}

	// Valid upload + save submission.
	up := callTool(t, srv, "moodle_draft_upload", map[string]any{
		"filename":       "lab1.pdf",
		"content_base64": base64.StdEncoding.EncodeToString([]byte("hello pdf")),
	})
	if !asBool(up["ok"]) {
		t.Fatalf("upload failed: %v", up)
	}
	save := callTool(t, srv, "moodle_assignment_save_submission", map[string]any{
		"assignid":      501,
		"online_text":   "updated answer",
		"draft_itemids": []int64{7777},
	})
	if !asBool(save["ok"]) {
		t.Fatalf("save submission failed: %v", save)
	}

	// Dry-run submit returns confirm_token.
	dry := callTool(t, srv, "moodle_assignment_submit", map[string]any{"assignid": 501})
	if !asBool(dry["ok"]) {
		t.Fatalf("dry_run failed: %v", dry)
	}
	token1 := dry["data"].(map[string]any)["confirm_token"].(string)
	if token1 == "" || m.submitted {
		t.Fatalf("expected dry_run confirm token without submitting")
	}

	// Modify draft between dry_run and confirm -> draft_changed!
	m.mu.Lock()
	m.draftText = "drifted content"
	m.mu.Unlock()
	drift := callTool(t, srv, "moodle_assignment_submit", map[string]any{
		"assignid":      501,
		"confirm_token": token1,
	})
	if asBool(drift["ok"]) || drift["error"].(map[string]any)["code"] != ErrCodeDraftChanged {
		t.Fatalf("expected draft_changed error, got %v", drift)
	}

	// Fresh dry_run -> confirm -> real submit (immediately, no sleep needed between dry_run and confirm!).
	dry2 := callTool(t, srv, "moodle_assignment_submit", map[string]any{"assignid": 501})
	token2 := dry2["data"].(map[string]any)["confirm_token"].(string)

	okSub := callTool(t, srv, "moodle_assignment_submit", map[string]any{
		"assignid":      501,
		"confirm_token": token2,
	})
	if !asBool(okSub["ok"]) || !m.submitted {
		t.Fatalf("expected submit success, got %v", okSub)
	}

	// Second submit within 60s for same assignment -> rate_limited.
	dryRate := callTool(t, srv, "moodle_assignment_submit", map[string]any{"assignid": 501})
	tokRate := dryRate["data"].(map[string]any)["confirm_token"].(string)
	rlSub := callTool(t, srv, "moodle_assignment_submit", map[string]any{
		"assignid":      501,
		"confirm_token": tokRate,
	})
	if asBool(rlSub["ok"]) || rlSub["error"].(map[string]any)["code"] != ErrCodeRateLimited {
		t.Fatalf("expected rate_limited on second submit within 60s, got %v", rlSub)
	}

	// Replay same token after rate-limit window -> confirm_token_replayed.
	p.limiter.now = func() time.Time { return m.now.Add(180 * time.Second) }
	replay := callTool(t, srv, "moodle_assignment_submit", map[string]any{
		"assignid":      501,
		"confirm_token": token2,
	})
	if asBool(replay["ok"]) || replay["error"].(map[string]any)["code"] != ErrCodeConfirmReplayed {
		t.Fatalf("expected confirm_token_replayed, got %v", replay)
	}

	// Remove submission dry_run + confirm.
	remDry := callTool(t, srv, "moodle_assignment_remove_submission", map[string]any{"assignid": 501})
	remTok := remDry["data"].(map[string]any)["confirm_token"].(string)
	remOK := callTool(t, srv, "moodle_assignment_remove_submission", map[string]any{"assignid": 501, "confirm_token": remTok})
	if !asBool(remOK["ok"]) || !m.removed {
		t.Fatalf("expected remove success, got %v", remOK)
	}

	// Forum reply dry_run + confirm.
	frDry := callTool(t, srv, "moodle_forum_reply", map[string]any{"postid": 1001, "message": "谢谢老师"})
	frTok := frDry["data"].(map[string]any)["confirm_token"].(string)
	frOK := callTool(t, srv, "moodle_forum_reply", map[string]any{"postid": 1001, "message": "谢谢老师", "confirm_token": frTok})
	if !asBool(frOK["ok"]) || m.forumPosts != 1 {
		t.Fatalf("expected forum reply success, got %v", frOK)
	}

	// Mark read.
	mr := callTool(t, srv, "moodle_mark_read", map[string]any{"messageids": []int64{1201}})
	if !asBool(mr["ok"]) || len(m.markedRead) != 1 {
		t.Fatalf("expected mark read success, got %v", mr)
	}

	// Message send rate limit (5/min on real sends).
	p.limiter = NewRateLimiter()
	p.limiter.now = func() time.Time { return m.now }
	rateLimited := false
	for i := 0; i < 6; i++ {
		msg := fmt.Sprintf("hi %d", i)
		dryMsg := callTool(t, srv, "moodle_message_send", map[string]any{"to_userid": 5, "text": msg})
		tokMsg := dryMsg["data"].(map[string]any)["confirm_token"].(string)
		res := callTool(t, srv, "moodle_message_send", map[string]any{"to_userid": 5, "text": msg, "confirm_token": tokMsg})
		if !asBool(res["ok"]) {
			if res["error"].(map[string]any)["code"] == ErrCodeRateLimited {
				rateLimited = true
				break
			}
			t.Fatalf("unexpected error at i=%d: %v", i, res)
		}
	}
	if !rateLimited {
		t.Fatal("expected moodle_message_send to hit 5/min rate limit")
	}
}

func TestSSOFallbackAndAuthCircuitBreaker(t *testing.T) {
	m := newMockMoodle(t)
	m.disableWSWrites = true
	p, _, srv := setupPlugin(t, m)
	defer p.Stop(context.Background())

	if err := p.Configure(map[string]any{"write_mode": WriteModeConfirm}); err != nil {
		t.Fatal(err)
	}

	// Capabilities should mark write tools as "sso" fallback.
	caps := p.client.CachedCapabilities()
	if caps.Tools["moodle_assignment_save_submission"] != "sso" {
		t.Fatalf("expected sso fallback source, got %q", caps.Tools["moodle_assignment_save_submission"])
	}

	// Draft upload falls back to SSO repository_ajax.php.
	up := callTool(t, srv, "moodle_draft_upload", map[string]any{
		"filename":       "sso.pdf",
		"content_base64": base64.StdEncoding.EncodeToString([]byte("sso upload")),
	})
	if !asBool(up["ok"]) || up["meta"].(map[string]any)["source"] != "sso" {
		t.Fatalf("expected SSO upload, got %v", up)
	}

	// Save submission falls back to SSO lib/ajax/service.php.
	save := callTool(t, srv, "moodle_assignment_save_submission", map[string]any{
		"assignid":    501,
		"online_text": "via sso",
	})
	if !asBool(save["ok"]) || save["meta"].(map[string]any)["source"] != "sso" {
		t.Fatalf("expected SSO save submission, got %v", save)
	}

	// Verify captcha triggers auth_requires_user_action circuit breaker and notification.
	m2 := newMockMoodle(t)
	m2.disableWSWrites = true
	m2.ssoMode = "captcha"
	p2, host2, srv2 := setupPlugin(t, m2)
	defer p2.Stop(context.Background())
	_ = p2.Configure(map[string]any{"write_mode": WriteModeConfirm})

	res := callTool(t, srv2, "moodle_assignment_save_submission", map[string]any{
		"assignid":    501,
		"online_text": "blocked",
	})
	if asBool(res["ok"]) || res["error"].(map[string]any)["code"] != ErrCodeAuthRequired {
		t.Fatalf("expected auth_requires_user_action, got %v", res)
	}
	host2.mu.Lock()
	notifCount := len(host2.notifications)
	host2.mu.Unlock()
	if notifCount != 1 {
		t.Fatalf("expected 1 auth notification, got %d", notifCount)
	}

	// Verify RedactString and URL allowlist helpers.
	if strings.Contains(RedactString("https://moodle.scnu.edu.cn/a?wstoken="+mockToken), mockToken) {
		t.Fatal("RedactString failed to mask wstoken")
	}
	if _, err := url.Parse(m.server.URL); err != nil {
		t.Fatal(err)
	}
}

func TestVaultTokenKeyPrimaryAndLegacyFallback(t *testing.T) {
	if vaultKeyToken != "moodle_ws_token" {
		t.Fatalf("expected vaultKeyToken to be moodle_ws_token, got %q", vaultKeyToken)
	}

	m := newMockMoodle(t)

	// 1. Primary key moodle_ws_token works.
	host1 := newTestHost(t)
	_ = host1.Vault().Set("moodle_ws_token", []byte(mockToken))
	p1 := NewWithOptions(ClientOptions{
		MoodleBase:               m.server.URL,
		SSOBase:                  m.server.URL + "/AccountService",
		AllowInsecureHTTPForTest: true,
		Now:                      func() time.Time { return m.now },
	})
	if err := p1.Start(context.Background(), host1); err != nil {
		t.Fatalf("start with primary key failed: %v", err)
	}
	defer p1.Stop(context.Background())
	if p1.Status().State != plugin.Ready {
		t.Fatalf("expected Ready with primary key, got %+v", p1.Status())
	}

	// 2. Legacy key moodle_wstoken fallback works when primary key is absent.
	host2 := newTestHost(t)
	_ = host2.Vault().Set("moodle_wstoken", []byte(mockToken))
	p2 := NewWithOptions(ClientOptions{
		MoodleBase:               m.server.URL,
		SSOBase:                  m.server.URL + "/AccountService",
		AllowInsecureHTTPForTest: true,
		Now:                      func() time.Time { return m.now },
	})
	if err := p2.Start(context.Background(), host2); err != nil {
		t.Fatalf("start with legacy key failed: %v", err)
	}
	defer p2.Stop(context.Background())
	if p2.Status().State != plugin.Ready {
		t.Fatalf("expected Ready with legacy key fallback, got %+v", p2.Status())
	}

	// 3. Primary key takes precedence over legacy key when both exist.
	host3 := newTestHost(t)
	_ = host3.Vault().Set("moodle_ws_token", []byte(mockToken))
	_ = host3.Vault().Set("moodle_wstoken", []byte("stale-legacy-token"))
	c3 := NewClient(host3, ClientOptions{MoodleBase: m.server.URL, AllowInsecureHTTPForTest: true})
	if got := c3.getMoodleToken(); got != mockToken {
		t.Fatalf("expected primary token %q to take precedence over legacy, got %q", mockToken, got)
	}
}

func TestLazySpecsAndNoDNDInSchema(t *testing.T) {
	p := New()

	// Lazy initialization: specs must not be built inside New/NewWithOptions.
	if p.specs != nil || p.specMap != nil {
		t.Fatal("expected buildToolSpecs to be lazy until Tools() or dispatchTool() is called")
	}

	// Schema must have 7 fields and must not contain "dnd".
	schema := p.Schema()
	if len(schema) != 7 {
		t.Fatalf("expected 7 schema fields after removing dnd, got %d", len(schema))
	}
	for _, f := range schema {
		if f.Key == "dnd" {
			t.Fatal("dnd must be removed from Schema()")
		}
	}
	if _, hasDND := p.Config()["dnd"]; hasDND {
		t.Fatal("dnd must be removed from defaultConfig()")
	}

	// Configure must silently ignore legacy "dnd" key without error or persisting it.
	if err := p.Configure(map[string]any{"dnd": true, "max_upload_mb": 32}); err != nil {
		t.Fatalf("Configure should silently ignore legacy dnd, got err: %v", err)
	}
	cfg := p.Config()
	if _, hasDND := cfg["dnd"]; hasDND {
		t.Fatal("ignored dnd key must not be added to Config()")
	}
	if cfg["max_upload_mb"] != 32 {
		t.Fatalf("expected max_upload_mb=32, got %v", cfg["max_upload_mb"])
	}

	// Calling Tools() initializes specs lazily.
	tools := p.Tools()
	if len(tools) != 22 || len(p.specs) != 22 || len(p.specMap) != 22 {
		t.Fatalf("expected 22 lazy-initialized tools, got tools=%d specs=%d", len(tools), len(p.specs))
	}
}

func TestMCPPromptsAndScenarioPrompts(t *testing.T) {
	m := newMockMoodle(t)
	p, _, srv := setupPlugin(t, m)
	defer p.Stop(context.Background())

	// 1. initialize advertises prompts capability.
	initRaw, _ := srv.HandleMessage(context.Background(), []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`))
	var initResp struct {
		Result mcp.InitializeResult `json:"result"`
		Error  *mcp.RPCError        `json:"error"`
	}
	if err := json.Unmarshal(initRaw, &initResp); err != nil || initResp.Error != nil {
		t.Fatalf("initialize failed: %v (%s)", err, initRaw)
	}
	if initResp.Result.Capabilities.Prompts == nil {
		t.Fatal("expected prompts capability advertised in initialize")
	}

	// 2. prompts/list returns all 6 curated prompts.
	listRaw, _ := srv.HandleMessage(context.Background(), []byte(`{"jsonrpc":"2.0","id":2,"method":"prompts/list"}`))
	var listResp struct {
		Result mcp.ListPromptsResult `json:"result"`
		Error  *mcp.RPCError         `json:"error"`
	}
	if err := json.Unmarshal(listRaw, &listResp); err != nil || listResp.Error != nil {
		t.Fatalf("prompts/list failed: %v (%s)", err, listRaw)
	}
	expectedIDs := []string{
		"weekly_ddl_digest",
		"course_review_notes",
		"assignment_prep_plan",
		"unread_announcements_summary",
		"quiz_study_checklist",
		"assistant_guide",
	}
	if len(listResp.Result.Prompts) != len(expectedIDs) {
		t.Fatalf("expected %d prompts, got %d", len(expectedIDs), len(listResp.Result.Prompts))
	}
	for i, id := range expectedIDs {
		if listResp.Result.Prompts[i].Name != id {
			t.Fatalf("prompt[%d] expected %q, got %q", i, id, listResp.Result.Prompts[i].Name)
		}
	}

	// 3. prompts/get renders prompt with arguments.
	getRaw, _ := srv.HandleMessage(context.Background(), []byte(`{"jsonrpc":"2.0","id":3,"method":"prompts/get","params":{"name":"weekly_ddl_digest","arguments":{"days":"14"}}}`))
	var getResp struct {
		Result mcp.GetPromptResult `json:"result"`
		Error  *mcp.RPCError       `json:"error"`
	}
	if err := json.Unmarshal(getRaw, &getResp); err != nil || getResp.Error != nil {
		t.Fatalf("prompts/get failed: %v (%s)", err, getRaw)
	}
	if len(getResp.Result.Messages) != 1 || !strings.Contains(getResp.Result.Messages[0].Content.Text, "14 天") {
		t.Fatalf("unexpected weekly_ddl_digest message: %+v", getResp.Result)
	}

	// 4. prompts/get for assistant_guide matches AssistantGuidePrompt().
	guideRaw, _ := srv.HandleMessage(context.Background(), []byte(`{"jsonrpc":"2.0","id":4,"method":"prompts/get","params":{"name":"assistant_guide"}}`))
	var guideResp struct {
		Result mcp.GetPromptResult `json:"result"`
		Error  *mcp.RPCError       `json:"error"`
	}
	if err := json.Unmarshal(guideRaw, &guideResp); err != nil || guideResp.Error != nil {
		t.Fatalf("prompts/get assistant_guide failed: %v (%s)", err, guideRaw)
	}
	if len(guideResp.Result.Messages) != 1 || guideResp.Result.Messages[0].Content.Text != AssistantGuidePrompt() {
		t.Fatalf("assistant_guide prompt mismatch")
	}

	// 5. prompts/get for unknown prompt returns ErrInvalidParams.
	unknownRaw, _ := srv.HandleMessage(context.Background(), []byte(`{"jsonrpc":"2.0","id":5,"method":"prompts/get","params":{"name":"nonexistent"}}`))
	var errResp mcp.Response
	if err := json.Unmarshal(unknownRaw, &errResp); err != nil || errResp.Error == nil || errResp.Error.Code != mcp.ErrInvalidParams {
		t.Fatalf("expected ErrInvalidParams for unknown prompt, got %s", unknownRaw)
	}

	// 6. Exported ScenarioPrompts() returns 6 valid cards.
	cards := ScenarioPrompts()
	if len(cards) != 6 {
		t.Fatalf("expected 6 scenario prompts, got %d", len(cards))
	}
	for _, c := range cards {
		if c.ID == "" || c.Title == "" || c.Description == "" || c.Icon == "" || c.Prompt == "" {
			t.Fatalf("incomplete scenario prompt card: %+v", c)
		}
		if strings.Contains(c.Icon, "pencil") || strings.Contains(c.Icon, "edit") {
			t.Fatalf("disallowed pencil icon in prompt card: %+v", c)
		}
		if strings.Contains(c.Prompt, "moodle_") {
			t.Fatalf("scenario prompt should use natural language without raw tool names: %+v", c)
		}
	}
	if strings.Contains(AssistantGuidePrompt(), "moodle_") {
		t.Fatalf("assistant guide prompt should use natural language without raw tool names")
	}
}
