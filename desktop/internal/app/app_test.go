package app

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"log/slog"
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/notify"
	"github.com/azurenigmas/scnujw/desktop/internal/platform"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/pages"
	"github.com/azurenigmas/scnujw/desktop/internal/vault"
	"github.com/egoist/mygo"
)

func TestHostBridgesAndRedactsLogs(t *testing.T) {
	dir := t.TempDir()
	v, err := vault.Open(dir)
	if err != nil {
		t.Fatalf("vault.Open: %v", err)
	}
	var logBuf bytes.Buffer
	base := slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelInfo})

	var gotToast string
	var gotNotify plugin.NotifyRequest
	var gotEvent plugin.Event

	h := NewHost(HostOptions{
		Vault:  v,
		Paths:  platform.ResolvePathsWithRoot(dir, dir),
		Logger: slog.New(base),
		OnToast: func(msg string) {
			gotToast = msg
		},
		OnNotify: func(req plugin.NotifyRequest) {
			gotNotify = req
		},
		OnEmit: func(ev plugin.Event) {
			gotEvent = ev
		},
	})

	if err := h.Vault().Set("k", []byte("val")); err != nil {
		t.Fatalf("vault set: %v", err)
	}
	if !h.Vault().Has("k") {
		t.Fatal("expected vault key present")
	}
	if h.Paths().UserData == "" || h.Paths().Downloads == "" {
		t.Fatal("expected resolved paths")
	}

	h.Toast("hello")
	h.Notify(plugin.NotifyRequest{ID: "n1", Title: "T", Body: "B"})
	h.Emit(plugin.Event{PluginID: "moodle-mcp", Kind: "status"})
	h.Log().Info("auth check", "wstoken", "0123456789abcdef0123456789abcdef")

	if gotToast != "hello" || gotNotify.ID != "n1" || gotEvent.Kind != "status" {
		t.Fatalf("host callbacks mismatch: toast=%q notify=%+v event=%+v", gotToast, gotNotify, gotEvent)
	}
	if bytes.Contains(logBuf.Bytes(), []byte("0123456789abcdef0123456789abcdef")) {
		t.Fatalf("secret leaked in redacted host log: %s", logBuf.String())
	}
}

func TestParseDeepLinkRoute(t *testing.T) {
	tests := []struct {
		raw     string
		wantOK  bool
		wantR   domain.Route
		wantTab int
		wantTgt string
		wantID  string
	}{
		{"scnujw://assign/42", true, domain.RouteMoodle, 0, "assign", "42"},
		{"scnujw://course/c-101", true, domain.RouteTimetable, 0, "course", "c-101"},
		{"scnujw://grades", true, domain.RouteGrades, 0, "grades", ""},
		{"scnujw://inbox", true, domain.RouteTools, 3, "inbox", ""},
		{"scnujw://login", true, domain.RouteLogin, 0, "login", ""},
		{"scnujw://plugins", true, domain.RoutePlugins, 0, "plugins", ""},
		{"scnujw://timetable", true, domain.RouteTimetable, 0, "timetable", ""},
		{"https://example.com", false, "", 0, "", ""},
		{"scnujw://unknown", false, "", 0, "", ""},
	}
	for _, tc := range tests {
		r, tab, tgt, id, ok := ParseDeepLinkRoute(tc.raw)
		if ok != tc.wantOK || r != tc.wantR || tab != tc.wantTab || tgt != tc.wantTgt || id != tc.wantID {
			t.Errorf("ParseDeepLinkRoute(%q) = (%q, %d, %q, %q, %v), want (%q, %d, %q, %q, %v)",
				tc.raw, r, tab, tgt, id, ok, tc.wantR, tc.wantTab, tc.wantTgt, tc.wantID, tc.wantOK)
		}
	}
}

func TestTrayIconGenerationAndCaching(t *testing.T) {
	for _, dark := range []bool{false, true} {
		data := generateTrayIconPNG(dark)
		if len(data) == 0 {
			t.Fatalf("empty tray icon for dark=%v", dark)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("decode tray icon dark=%v: %v", dark, err)
		}
		if img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
			t.Fatalf("tray icon size = %v, want 32x32", img.Bounds())
		}
		// Second call returns the exact cached slice header.
		again := generateTrayIconPNG(dark)
		if &data[0] != &again[0] {
			t.Fatalf("expected cached PNG slice for dark=%v", dark)
		}
	}
}

func TestFriendlyError(t *testing.T) {
	if got := FriendlyError(errors.New("dial tcp 1.2.3.4:443: i/o timeout")); got != "请求超时，请检查网络连接" {
		t.Fatalf("timeout error got %q", got)
	}
	if got := FriendlyError(errors.New("HTTP 502 Bad Gateway")); got != "学校服务暂时不可用，请稍后重试" {
		t.Fatalf("502 error got %q", got)
	}
	if got := FriendlyError(errors.New("HTTP 401 Unauthorized")); got != "登录状态已失效或无权访问，请重新登录" {
		t.Fatalf("401 error got %q", got)
	}
}

func assertInsideWorkArea(t *testing.T, label string, r, wa mygo.Rectangle) {
	t.Helper()
	if r.X < wa.X || r.Y < wa.Y || r.X+r.Width > wa.X+wa.Width || r.Y+r.Height > wa.Y+wa.Height {
		t.Fatalf("%s: bounds %+v overflows work area %+v", label, r, wa)
	}
	if r.Width < minWinW {
		t.Fatalf("%s: width %d < minWinW %d", label, r.Width, minWinW)
	}
	if r.Height < minWinH && wa.Height >= minWinH {
		t.Fatalf("%s: height %d < minWinH %d", label, r.Height, minWinH)
	}
}

func TestClampBoundsToWorkAreaMultiDPIAndMultiMonitor(t *testing.T) {
	cases := []struct {
		name   string
		input  mygo.Rectangle
		wa     mygo.Rectangle
		margin int
		wantW  int
		wantH  int
	}{
		{
			name:   "1080p@100% standard off-edge",
			input:  mygo.Rectangle{X: 1600, Y: 800, Width: standardDefaultW, Height: standardDefaultH},
			wa:     mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040},
			margin: winWorkMargin,
			wantW:  standardDefaultW,
			wantH:  standardDefaultH,
		},
		{
			name:   "1080p@100% vertical centered",
			input:  mygo.Rectangle{X: 760, Y: 160, Width: verticalDefaultW, Height: verticalDefaultH},
			wa:     mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040},
			margin: winWorkMargin,
			wantW:  verticalDefaultW,
			wantH:  verticalDefaultH,
		},
		{
			name:   "1080p@150% (672 DIP) standard fits",
			input:  mygo.Rectangle{X: 100, Y: 10, Width: standardDefaultW, Height: standardDefaultH},
			wa:     mygo.Rectangle{X: 0, Y: 0, Width: 1280, Height: 672},
			margin: winWorkMargin,
			wantW:  standardDefaultW,
			wantH:  standardDefaultH,
		},
		{
			name:   "1080p@150% (672 DIP) vertical clamps height cleanly",
			input:  mygo.Rectangle{X: 440, Y: -40, Width: verticalDefaultW, Height: verticalDefaultH},
			wa:     mygo.Rectangle{X: 0, Y: 0, Width: 1280, Height: 672},
			margin: winWorkMargin,
			wantW:  verticalDefaultW,
			wantH:  672 - winWorkMargin*2,
		},
		{
			name:   "1080p@200% (500 DIP) standard clamps both width and height",
			input:  mygo.Rectangle{X: -50, Y: -50, Width: standardDefaultW, Height: standardDefaultH},
			wa:     mygo.Rectangle{X: 0, Y: 0, Width: 960, Height: 500},
			margin: winWorkMargin,
			wantW:  960 - winWorkMargin*2,
			wantH:  500 - winWorkMargin*2,
		},
		{
			name:   "1080p@200% (500 DIP) vertical clamps height to 476",
			input:  mygo.Rectangle{X: 280, Y: 0, Width: verticalDefaultW, Height: verticalDefaultH},
			wa:     mygo.Rectangle{X: 0, Y: 0, Width: 960, Height: 500},
			margin: winWorkMargin,
			wantW:  verticalDefaultW,
			wantH:  500 - winWorkMargin*2,
		},
		{
			name:   "dual-monitor left negative coordinates",
			input:  mygo.Rectangle{X: -2100, Y: -30, Width: verticalDefaultW, Height: verticalDefaultH},
			wa:     mygo.Rectangle{X: -1920, Y: 0, Width: 1920, Height: 1040},
			margin: winWorkMargin,
			wantW:  verticalDefaultW,
			wantH:  verticalDefaultH,
		},
		{
			name:   "dual-monitor right offset coordinates",
			input:  mygo.Rectangle{X: 3500, Y: 900, Width: standardDefaultW, Height: standardDefaultH},
			wa:     mygo.Rectangle{X: 1920, Y: -180, Width: 1440, Height: 860},
			margin: winWorkMargin,
			wantW:  standardDefaultW,
			wantH:  standardDefaultH,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := clampBoundsToWorkArea(tc.input, tc.wa, tc.margin)
			assertInsideWorkArea(t, tc.name, got, tc.wa)
			if got.Width != tc.wantW || got.Height != tc.wantH {
				t.Fatalf("got size (%d,%d), want (%d,%d) (rect=%+v)", got.Width, got.Height, tc.wantW, tc.wantH, got)
			}
		})
	}
}

func TestComputeModeBoundsCenterPreservationAndMultiMonitorRestore(t *testing.T) {
	leftDisp := mygo.Display{
		ID:       1,
		Bounds:   mygo.Rectangle{X: -1920, Y: 0, Width: 1920, Height: 1080},
		WorkArea: mygo.Rectangle{X: -1920, Y: 0, Width: 1920, Height: 1040},
	}
	primaryDisp := mygo.Display{
		ID:       2,
		Primary:  true,
		Bounds:   mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080},
		WorkArea: mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040},
	}
	dpi150Disp := mygo.Display{
		ID:          3,
		ScaleFactor: 1.5,
		Bounds:      mygo.Rectangle{X: 1920, Y: 0, Width: 1280, Height: 720},
		WorkArea:    mygo.Rectangle{X: 1920, Y: 0, Width: 1280, Height: 672},
	}
	displays := []mygo.Display{leftDisp, primaryDisp, dpi150Disp}

	t.Run("preserve center when no saved bounds", func(t *testing.T) {
		cur := mygo.Rectangle{X: 500, Y: 200, Width: standardDefaultW, Height: standardDefaultH}
		curCX := cur.X + cur.Width/2
		curCY := cur.Y + cur.Height/2

		got := computeModeBounds(cur, primaryDisp.WorkArea, displays, domain.WindowVertical, nil)
		assertInsideWorkArea(t, "center vertical", got, primaryDisp.WorkArea)
		gotCX := got.X + got.Width/2
		gotCY := got.Y + got.Height/2
		if gotCX != curCX || gotCY != curCY {
			t.Fatalf("center shifted: got (%d,%d), want (%d,%d)", gotCX, gotCY, curCX, curCY)
		}
	})

	t.Run("restore saved bounds onto connected negative-X secondary display", func(t *testing.T) {
		saved := &domain.WindowBounds{X: -1400, Y: 120, Width: 420, Height: 760}
		got := computeModeBounds(mygo.Rectangle{X: 200, Y: 100, Width: 980, Height: 640}, primaryDisp.WorkArea, displays, domain.WindowVertical, saved)
		assertInsideWorkArea(t, "left monitor restore", got, leftDisp.WorkArea)
		if got.X != -1400 || got.Y != 120 || got.Width != 420 || got.Height != 760 {
			t.Fatalf("unexpected left monitor bounds: %+v", got)
		}
	})

	t.Run("restore saved bounds onto 150% DPI monitor clamps height to 648", func(t *testing.T) {
		saved := &domain.WindowBounds{X: 2200, Y: 50, Width: 400, Height: 720}
		got := computeModeBounds(mygo.Rectangle{}, primaryDisp.WorkArea, displays, domain.WindowVertical, saved)
		assertInsideWorkArea(t, "150% monitor restore", got, dpi150Disp.WorkArea)
		if got.Height != 672-winWorkMargin*2 {
			t.Fatalf("expected clamped height %d, got %d", 672-winWorkMargin*2, got.Height)
		}
	})

	t.Run("disconnected saved display falls back cleanly to active work area", func(t *testing.T) {
		saved := &domain.WindowBounds{X: 4500, Y: 200, Width: 420, Height: 720}
		wa200 := mygo.Rectangle{X: 0, Y: 0, Width: 960, Height: 500}
		got := computeModeBounds(mygo.Rectangle{}, wa200, []mygo.Display{{Primary: true, Bounds: wa200, WorkArea: wa200}}, domain.WindowVertical, saved)
		assertInsideWorkArea(t, "disconnected fallback", got, wa200)
		if got.Height != 500-winWorkMargin*2 {
			t.Fatalf("expected height %d, got %d", 500-winWorkMargin*2, got.Height)
		}
	})
}

func TestShouldStartupAutoSyncGate(t *testing.T) {
	now := time.Date(2026, 4, 10, 10, 0, 0, 0, time.Local)

	t.Run("auth broken circuit breaker halts sync", func(t *testing.T) {
		cfg := domain.DefaultSettings()
		cfg.AuthBrokenReason = "密码已修改"
		cfg.LastSyncAt = now.Add(-2 * time.Hour).UnixMilli()
		syncNow, halted := shouldStartupAutoSync(cfg, 10, now)
		if syncNow || !halted {
			t.Fatalf("got (sync=%v, halted=%v), want (false, true)", syncNow, halted)
		}
	})

	t.Run("fresh cache within 15m TTL skips network", func(t *testing.T) {
		cfg := domain.DefaultSettings()
		cfg.LastSyncAt = now.Add(-5 * time.Minute).UnixMilli()
		syncNow, halted := shouldStartupAutoSync(cfg, 8, now)
		if syncNow || halted {
			t.Fatalf("got (sync=%v, halted=%v), want (false, false)", syncNow, halted)
		}
	})

	t.Run("empty courses still triggers sync even if timestamp recent", func(t *testing.T) {
		cfg := domain.DefaultSettings()
		cfg.LastSyncAt = now.Add(-2 * time.Minute).UnixMilli()
		syncNow, halted := shouldStartupAutoSync(cfg, 0, now)
		if !syncNow || halted {
			t.Fatalf("got (sync=%v, halted=%v), want (true, false)", syncNow, halted)
		}
	})

	t.Run("stale cache beyond 15m TTL triggers sync", func(t *testing.T) {
		cfg := domain.DefaultSettings()
		cfg.LastSyncAt = now.Add(-16 * time.Minute).UnixMilli()
		syncNow, halted := shouldStartupAutoSync(cfg, 8, now)
		if !syncNow || halted {
			t.Fatalf("got (sync=%v, halted=%v), want (true, false)", syncNow, halted)
		}
	})
}

func TestResetStateOnLogoutClearsAllUserSignals(t *testing.T) {
	st := pages.NewState()
	st.LoggedIn.Set(true)
	st.StudentID.Set("20240001")
	st.StudentName.Set("张三")
	st.AuthBrokenReason.Set("需要验证")
	st.Courses.Set([]domain.Course{{ID: "c1"}})
	st.Grades.Set([]domain.Grade{{ID: "g1"}})
	st.SecondClassGrades.Set([]domain.SecondClassGrade{{ID: "sc1"}})
	st.Exams.Set([]domain.Exam{{ID: "e1"}})
	st.MoodleCourses.Set([]domain.MoodleCourse{{ID: 1}})
	st.Assignments.Set([]domain.Assignment{{ID: "a1"}})
	st.MoodleErrors.Set(map[string]string{"moodle": "err"})
	st.PairingActive.Set(true)
	st.PairingQRPng.Set([]byte{1, 2, 3})
	st.AcademicOverview.Set(&domain.AcademicOverview{GPA: "3.9"})
	st.Textbooks.Set([]domain.Textbook{{ID: "tb1"}})
	st.Messages.Set([]domain.JwxtMessage{{ID: "m1"}})
	st.FilteredCourses.Set([]domain.FilteredCourse{{ID: "fc1"}})
	st.EvalCourses.Set([]domain.EvalCourse{{JxbID: "j1"}})
	st.MoodleTokenBound.Set(true)
	st.InspectorOpen.Set(true)
	st.HubSubPage.Set("grades")
	st.Route.Set(domain.RouteTimetable)

	resetStateOnLogout(st)

	if st.LoggedIn.Peek() || st.StudentID.Peek() != "" || st.AuthBrokenReason.Peek() != "" {
		t.Fatal("auth state not cleared")
	}
	if len(st.Courses.Peek()) != 0 || len(st.Grades.Peek()) != 0 || len(st.SecondClassGrades.Peek()) != 0 || len(st.Exams.Peek()) != 0 {
		t.Fatal("academic lists not cleared")
	}
	if len(st.MoodleCourses.Peek()) != 0 || len(st.Assignments.Peek()) != 0 || len(st.MoodleErrors.Peek()) != 0 {
		t.Fatal("moodle state not cleared")
	}
	if st.PairingActive.Peek() || len(st.PairingQRPng.Peek()) != 0 || st.MoodleTokenBound.Peek() {
		t.Fatal("pairing/token state not cleared")
	}
	if st.AcademicOverview.Peek() != nil || len(st.Textbooks.Peek()) != 0 || len(st.Messages.Peek()) != 0 || len(st.FilteredCourses.Peek()) != 0 || len(st.EvalCourses.Peek()) != 0 {
		t.Fatal("tools state not cleared")
	}
	if st.InspectorOpen.Peek() || st.HubSubPage.Peek() != "" || st.Route.Peek() != domain.RouteLogin {
		t.Fatal("navigation/shell state not reset")
	}
}

type stubNotifyBackend struct {
	name string
	sent int
}

func (s *stubNotifyBackend) Name() string                               { return s.name }
func (s *stubNotifyBackend) Send(_ context.Context, _ notify.Message) error { s.sent++; return nil }
func (s *stubNotifyBackend) Close(_ string) error                       { return nil }
func (s *stubNotifyBackend) ClearAll() error                            { return nil }

func TestSwapNotifyBackendSwapsAtomically(t *testing.T) {
	first := &stubNotifyBackend{name: "mygo"}
	second := &stubNotifyBackend{name: "winnotify->mygo"}

	sw := newSwapNotifyBackend(first)
	if sw.Name() != "mygo" {
		t.Fatalf("initial name = %q", sw.Name())
	}
	_ = sw.Send(context.Background(), notify.Message{ID: "1"})
	if first.sent != 1 {
		t.Fatalf("expected first.sent=1, got %d", first.sent)
	}

	sw.Set(second)
	if sw.Name() != "winnotify->mygo" {
		t.Fatalf("swapped name = %q", sw.Name())
	}
	_ = sw.Send(context.Background(), notify.Message{ID: "2"})
	if second.sent != 1 {
		t.Fatalf("expected second.sent=1, got %d", second.sent)
	}
}
