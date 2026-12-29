package widgets

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestButtonsAndIconButton(t *testing.T) {
	clicks := 0
	loading := ui.NewSignal(false)
	spinning := ui.NewSignal(false)
	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		ui.Row().Children(func() {
			Button("保存", ButtonOptions{Variant: VariantPrimary, Size: SizeMD, Icon: "check", Loading: loading.Get}, func() { clicks++ })
			Button("取消", ButtonOptions{Variant: VariantSecondary, Size: SizeSM}, func() {})
			Button("更多", ButtonOptions{Variant: VariantTertiary, Size: SizeLG}, func() {})
			Button("跳过", ButtonOptions{Variant: VariantGhost}, func() {})
			Button("撤销", ButtonOptions{Variant: VariantText}, func() {})
			IconButtonWith(IconButtonOptions{Icon: "rotate-cw", Tooltip: "同步", Label: "同步", Spinning: spinning.Get}, func() { clicks += 10 })
		})
	}, 640, 200)
	t.Cleanup(tt.Close)

	// Zero-idle rule: buttons with Loading/Spinning false must NOT request frames.
	tt.Advance(200 * time.Millisecond)
	if tt.Animating() || tt.FrameRequested() {
		t.Fatalf("idle Button/IconButtonWith must not spin (animating=%v requested=%v)", tt.Animating(), tt.FrameRequested())
	}

	if err := tt.Click("保存"); err != nil {
		t.Fatalf("click 保存: %v", err)
	}
	if err := tt.Click("同步"); err != nil {
		t.Fatalf("click 同步: %v", err)
	}
	if clicks != 11 {
		t.Fatalf("clicks = %d, want 11", clicks)
	}

	// Loading disables click and starts spinner.
	loading.Set(true)
	tt.Frame()
	if !tt.Animating() && !tt.FrameRequested() {
		t.Fatal("loading button should animate spinner")
	}
	_ = tt.Click("保存")
	if clicks != 11 {
		t.Fatalf("loading button must ignore clicks, got %d", clicks)
	}

	// Stopping loading returns to zero idle frames after transition settles.
	loading.Set(false)
	tt.Advance(400 * time.Millisecond)
	if tt.Animating() || tt.FrameRequested() {
		t.Fatalf("button must stop animating after loading ends (animating=%v requested=%v)", tt.Animating(), tt.FrameRequested())
	}

	// Spinning icon button animates while active and stops when idle.
	spinning.Set(true)
	tt.Frame()
	if !tt.Animating() && !tt.FrameRequested() {
		t.Fatal("spinning icon button should animate")
	}
	spinning.Set(false)
	tt.Advance(400 * time.Millisecond)
	if tt.Animating() || tt.FrameRequested() {
		t.Fatalf("icon button must stop animating after spinning ends (animating=%v requested=%v)", tt.Animating(), tt.FrameRequested())
	}
}

func TestMuseSidebarAndBadges(t *testing.T) {
	active := ui.NewSignal("timetable")
	moodleCount := ui.NewSignal(5)
	inboxDot := ui.NewSignal(true)
	settingsClicks := 0
	var sidebarEl ui.Element

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		sidebarEl = Sidebar(SidebarConfig{
			ActiveID: active,
			Items: []NavItem{
				{ID: "timetable", Icon: "calendar-days", Label: "课表", Shortcut: "Ctrl+1"},
				{ID: "moodle", Icon: "book-open", Label: "砺儒云", Shortcut: "Ctrl+2", BadgeCount: moodleCount.Get},
				{ID: "tools", Icon: "toolbox", Label: "教务", Shortcut: "Ctrl+4", BadgeDot: inboxDot.Get},
			},
			OnSettings: func() { settingsClicks++ },
		})
	}, 400, 600)
	t.Cleanup(tt.Close)

	if w := sidebarEl.Bounds().W; w != theme.SidebarRailWidth {
		t.Fatalf("sidebar width = %v, want %v", w, theme.SidebarRailWidth)
	}
	if !tt.HasText("5") {
		t.Fatalf("expected collapsed badge count '5' in texts: %q", tt.Texts())
	}
	moodleCount.Set(120)
	tt.Frame()
	if !tt.HasText("99+") {
		t.Fatalf("expected collapsed badge count '99+' in texts: %q", tt.Texts())
	}

	if err := tt.Click("砺儒云"); err != nil {
		t.Fatalf("click 砺儒云: %v", err)
	}
	if active.Peek() != "moodle" {
		t.Fatalf("active = %q, want moodle", active.Peek())
	}
	if err := tt.Click("设置"); err != nil {
		t.Fatalf("click 设置: %v", err)
	}
	if settingsClicks != 1 || active.Peek() != "settings" {
		t.Fatalf("settingsClicks=%d active=%q", settingsClicks, active.Peek())
	}

	tt.Advance(600 * time.Millisecond)
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}

func TestFloatingBottomNav(t *testing.T) {
	tab := ui.NewSignal(0)
	var bar ui.Element
	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		bar = FloatingBottomNav(tab.Get, []BottomNavItem{
			{Icon: "calendar-days", Label: "课表", OnClick: func() { tab.Set(0) }},
			{Icon: "layout-grid", Label: "功能", OnClick: func() { tab.Set(1) }},
			{Icon: "user-round", Label: "我的", OnClick: func() { tab.Set(2) }},
		})
	}, 400, 120)
	t.Cleanup(tt.Close)

	b := bar.Bounds()
	if b.W != 226 || b.H != 58 {
		t.Fatalf("bottom nav bounds = %.1fx%.1f, want 226x58", b.W, b.H)
	}
	if err := tt.Click("功能"); err != nil {
		t.Fatalf("click 功能: %v", err)
	}
	if tab.Peek() != 1 {
		t.Fatalf("tab = %d, want 1", tab.Peek())
	}
	tt.Advance(800 * time.Millisecond)
	if err := tt.Click("我的"); err != nil {
		t.Fatalf("click 我的: %v", err)
	}
	if tab.Peek() != 2 {
		t.Fatalf("tab = %d, want 2", tab.Peek())
	}
	tt.Advance(800 * time.Millisecond)
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}

func TestIconSegmentedAndTabs(t *testing.T) {
	segIdx := ui.NewSignal(0)
	tabIdx := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		ui.Column().Children(func() {
			IconSegmented(segIdx, "成绩视图", []IconTabItem{
				{ID: "grades", Icon: "chart-column-increasing", Label: "成绩", ShowLabel: true},
				{ID: "exams", Icon: "clipboard-check", Label: "考试", ShowLabel: true},
			})
			IconTabs(tabIdx, "教务工具", []IconTabItem{
				{ID: "academic", Icon: "graduation-cap", Label: "学业进度", ShowLabel: true},
				{ID: "cert", Icon: "certificate", Label: "电子证明", ShowLabel: true},
			})
		})
	}, 500, 200)
	t.Cleanup(tt.Close)

	if err := tt.Click("考试"); err != nil {
		t.Fatalf("click 考试: %v", err)
	}
	if segIdx.Peek() != 1 {
		t.Fatalf("segIdx = %d, want 1", segIdx.Peek())
	}
	if err := tt.Click("电子证明"); err != nil {
		t.Fatalf("click 电子证明: %v", err)
	}
	if tabIdx.Peek() != 1 {
		t.Fatalf("tabIdx = %d, want 1", tabIdx.Peek())
	}
	tt.Advance(600 * time.Millisecond)
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}

func TestAmbientCanvasChartsAndGlassCard(t *testing.T) {
	prog := ui.NewSignal[float32](0.35)
	scores := ui.NewSignalFunc([]float64{78, 86, 94, 89, 91}, nil)
	cardClicks := 0

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		AmbientCanvas(func() {
			GlassCard(theme.RadiusLG, s.Padding(16), func() { cardClicks++ }, func() {
				ui.Text("学业概览")
				CompletionRing(prog.Get, 44, 4.5, theme.C.Ink)
				ScoreSparkBars(scores.Get, 28)
			})
		})
	}, 420, 320)
	t.Cleanup(tt.Close)

	if !tt.HasText("学业概览") {
		t.Fatalf("missing GlassCard text: %q", tt.Texts())
	}
	if err := tt.Click("学业概览"); err != nil {
		t.Fatalf("click GlassCard: %v", err)
	}
	if cardClicks != 1 {
		t.Fatalf("cardClicks = %d, want 1", cardClicks)
	}

	prog.Set(0.85)
	scores.Set([]float64{82, 95, 90})
	tt.Advance(700 * time.Millisecond)
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}

func TestSemesterStartSheet(t *testing.T) {
	open := ui.NewSignal(true)
	term := domain.Term{XNM: "2026", XQM: "3"}
	defaultMonday := jwxt.DefaultTermStart(term)
	var confirmed time.Time
	resetCalled := false

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		SemesterStartSheet(SemesterStartSheetOptions{
			Open:         open,
			Term:         func() domain.Term { return term },
			CurrentStart: func() time.Time { return defaultMonday },
			IsCustom:     func() bool { return false },
			OnConfirm:    func(m time.Time) { confirmed = m },
			OnReset:      func() { resetCalled = true },
		})
	}, 420, 720)
	t.Cleanup(tt.Close)

	if !tt.HasText("开学日期") || !tt.HasText("默认周一") {
		t.Fatalf("missing sheet texts: %q", tt.Texts())
	}
	if err := tt.Click("推后一周"); err != nil {
		t.Fatalf("click 推后一周: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已手动调整") {
		t.Fatalf("expected 已手动调整 badge after stepping: %q", tt.Texts())
	}
	if err := tt.Click("完成"); err != nil {
		t.Fatalf("click 完成: %v", err)
	}
	want := jwxt.MondayOf(defaultMonday.AddDate(0, 0, 7))
	if !confirmed.Equal(want) {
		t.Fatalf("confirmed = %v, want %v", confirmed, want)
	}
	if open.Peek() {
		t.Fatal("sheet should close after confirm")
	}

	// Re-open with custom state and verify 恢复默认 works.
	open.Set(true)
	tt.Frame()
	if err := tt.Click("推后一周"); err != nil {
		t.Fatalf("click 推后一周: %v", err)
	}
	if err := tt.Click("恢复默认"); err != nil {
		t.Fatalf("click 恢复默认: %v", err)
	}
	if !resetCalled {
		t.Fatal("expected OnReset called")
	}
}

func makeTestPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if (x+y)%2 == 0 {
				img.Set(x, y, color.Black)
			} else {
				img.Set(x, y, color.White)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode test png: %v", err)
	}
	return buf.Bytes()
}

func TestMoodleBindingPanel(t *testing.T) {
	bound := ui.NewSignal(false)
	mode := ui.NewSignal(domain.MoodleModeMobileSync)
	active := ui.NewSignal(false)
	qrPng := ui.NewSignalFunc([]byte(nil), nil)
	expiresAt := ui.NewSignal[int64](0)
	status := ui.NewSignal("")
	errMsg := ui.NewSignal("")

	started := 0
	stopped := 0
	submitted := ""
	fetched := 0
	resetExplicit := 0

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		MoodleBindingPanel(MoodleBindingOptions{
			Bound:            bound.Get,
			Mode:             mode.Get,
			PairingActive:    active.Get,
			PairingQRPng:     qrPng.Get,
			PairingExpiresAt: expiresAt.Get,
			PairingStatus:    status.Get,
			PairingError:     errMsg.Get,
			OnModeChange:     func(m string) { mode.Set(m) },
			OnStartPairing:   func() { started++ },
			OnStopPairing:    func() { stopped++ },
			OnSubmitManual:   func(tok string) { submitted = tok },
			OnFetchDirect:    func() { fetched++ },
			OnResetExplicit:  func() { resetExplicit++ },
			OnReadClipboard:  func() string { return "0123456789abcdef0123456789abcdef" },
		})
	}, 420, 760)
	t.Cleanup(tt.Close)

	// Idle state must not spin continuously.
	tt.Advance(250 * time.Millisecond)
	if tt.Animating() || tt.FrameRequested() {
		t.Fatalf("idle MoodleBindingPanel must not spin (animating=%v requested=%v)", tt.Animating(), tt.FrameRequested())
	}

	if err := tt.Click("生成同步二维码"); err != nil {
		t.Fatalf("click 生成同步二维码: %v", err)
	}
	if started != 1 {
		t.Fatalf("started = %d, want 1", started)
	}

	// Activate pairing with QR PNG + countdown.
	qrPng.Set(makeTestPNG(t))
	expiresAt.Set(time.Now().Add(45 * time.Second).UnixMilli())
	active.Set(true)
	tt.Frame()
	if !tt.HasText("刷新二维码") {
		t.Fatalf("expected active pairing controls, got %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click 取消: %v", err)
	}
	if stopped != 1 {
		t.Fatalf("stopped = %d, want 1", stopped)
	}
	active.Set(false)
	tt.Frame()

	// Expand manual fallback, paste & submit.
	if err := tt.Click("无法扫码？手动粘贴 32 位密钥"); err != nil {
		t.Fatalf("click manual disclosure: %v", err)
	}
	tt.Frame()
	if err := tt.Click("粘贴"); err != nil {
		t.Fatalf("click 粘贴: %v", err)
	}
	if err := tt.Click("绑定"); err != nil {
		t.Fatalf("click 绑定: %v", err)
	}
	if submitted != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("submitted = %q, want 32-char token", submitted)
	}

	// Switch to standalone mode and test non-destructive fetch + two-step reset.
	if err := tt.Click("仅电脑端独立"); err != nil {
		t.Fatalf("click 仅电脑端独立: %v", err)
	}
	tt.Frame()
	if mode.Peek() != domain.MoodleModeStandalone {
		t.Fatalf("mode = %q, want standalone", mode.Peek())
	}
	if err := tt.Click("尝试无损获取"); err != nil {
		t.Fatalf("click 尝试无损获取: %v", err)
	}
	if fetched != 1 {
		t.Fatalf("fetched = %d, want 1", fetched)
	}
	if err := tt.Click("重置并生成新密钥"); err != nil {
		t.Fatalf("click 重置并生成新密钥: %v", err)
	}
	if resetExplicit != 0 {
		t.Fatalf("first click must only arm reset, got resetExplicit=%d", resetExplicit)
	}
	tt.Frame()
	if err := tt.Click("确认重置（会使旧设备密钥失效）"); err != nil {
		t.Fatalf("click 确认重置: %v", err)
	}
	if resetExplicit != 1 {
		t.Fatalf("resetExplicit = %d, want 1", resetExplicit)
	}
}

func TestEmptyStates(t *testing.T) {
	retried := false
	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		ui.Column().Children(func() {
			EmptyState(EmptyPage, "inbox", "暂无作业", "当前没有待提交作业", EmptyAction{
				Label:   "重试",
				Primary: true,
				OnClick: func() { retried = true },
			})
			EmptyState(EmptyCard, "calendar-x", "暂无考试", "")
			EmptyState(EmptyRow, "search", "没有匹配结果", "")
			EmptyState(EmptyMenu, "", "暂无选项", "")
		})
	}, 600, 600)
	t.Cleanup(tt.Close)

	if !tt.HasText("暂无作业") || !tt.HasText("暂无考试") || !tt.HasText("没有匹配结果") || !tt.HasText("暂无选项") {
		t.Fatalf("missing empty state texts: %q", tt.Texts())
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("click 重试: %v", err)
	}
	if !retried {
		t.Fatal("expected retry callback called")
	}
}

func TestRoseLoaderReduceMotionNoIdleSpin(t *testing.T) {
	st := ui.NewSignal(AgentWorking)
	tt := ui.NewTesterWith(func() {
		theme.ApplyTheme(domain.ThemeLight)
		RoseLoader(st, 24, "MCP 状态")
	}, 120, 120, ui.TesterOptions{ReduceMotion: true})
	t.Cleanup(tt.Close)

	tt.Advance(200 * time.Millisecond)
	if tt.Animating() || tt.FrameRequested() {
		t.Fatalf("RoseLoader must not animate under ReduceMotion (animating=%v requested=%v)", tt.Animating(), tt.FrameRequested())
	}

	for _, next := range []AgentState{AgentThinking, AgentWaiting, AgentDone, AgentError, AgentIdle} {
		st.Set(next)
		tt.Advance(100 * time.Millisecond)
		if tt.Animating() || tt.FrameRequested() {
			t.Fatalf("RoseLoader state %v must not spin under ReduceMotion", next)
		}
	}
}

func TestRoseLoaderAnimatesNormallyAndSettlesOnDone(t *testing.T) {
	st := ui.NewSignal(AgentDone)
	tt := ui.NewTesterWith(func() {
		theme.ApplyTheme(domain.ThemeLight)
		RoseLoader(st, 24, "MCP 状态")
	}, 120, 120, ui.TesterOptions{ReduceMotion: false})
	t.Cleanup(tt.Close)

	// After 240ms fade + 420ms check draw = 660ms, it should settle cleanly.
	tt.Advance(900 * time.Millisecond)
	if tt.FrameRequested() {
		t.Fatal("AgentDone should stop requesting frames after settling")
	}
}

func TestDelayedFlagAntiFlicker(t *testing.T) {
	loading := ui.NewSignal(false)
	var shown ui.Reader[bool]
	tt := ui.NewTester(func() {
		shown = DelayedFlag(loading.Get, 300*time.Millisecond, 500*time.Millisecond)
		ui.Show(shown.Get, func() { ui.Text("SKELETON") })
	}, 200, 80)
	t.Cleanup(tt.Close)

	// Fast load (< 300ms) never flashes skeleton.
	loading.Set(true)
	tt.Advance(150 * time.Millisecond)
	loading.Set(false)
	tt.Advance(400 * time.Millisecond)
	if shown.Peek() {
		t.Fatal("fast load must not flash skeleton")
	}

	// Slow load (>= 300ms) shows skeleton and stays >= 500ms even if load finishes at 350ms.
	loading.Set(true)
	tt.Advance(320 * time.Millisecond)
	if !shown.Peek() {
		t.Fatal("skeleton should be visible after 300ms delay")
	}
	loading.Set(false)
	tt.Advance(200 * time.Millisecond)
	if !shown.Peek() {
		t.Fatal("skeleton must stay visible for at least 500ms")
	}
	tt.Advance(350 * time.Millisecond)
	if shown.Peek() {
		t.Fatal("skeleton should hide after minShow elapsed")
	}
}

func TestBadgesAndCards(t *testing.T) {
	num := ui.NewSignal("92.5")
	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		Card(func() {
			StatusBadge("即将截止", "flame", BadgeUrgent)
			StatusBadge("已就绪", "circle-check", BadgeSuccess)
			StatusBadge("异常", "circle-alert", BadgeDanger)
			StatusBadge("重点", "", BadgeInk)
			NumericText(num.Get)
			DotBadge(theme.C.Success, 8)
		})
	}, 300, 200)
	t.Cleanup(tt.Close)

	if !tt.HasText("即将截止") || !tt.HasText("92.5") {
		t.Fatalf("missing badge/numeric texts: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}
