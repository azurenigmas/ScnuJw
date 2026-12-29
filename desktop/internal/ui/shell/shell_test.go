package shell

import (
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/egoist/mygo/ui"
)

func countExact(texts []string, target string) int {
	n := 0
	for _, s := range texts {
		if s == target {
			n++
		}
	}
	return n
}

func TestAppShellDesktopPermanentSidebarAndShortcuts(t *testing.T) {
	active := ui.NewSignal(domain.RouteTimetable)
	synced := 0
	toggled := 0

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		AppShell(Config{
			ActiveRoute:        active,
			OnSync:             func() { synced++ },
			OnToggleWindowMode: func() { toggled++ },
			MoodleBadge:        func() int { return 3 },
			InboxBadge:         func() int { return 1 },
			Content: func(r domain.Route) {
				ui.Text("PAGE:" + string(r))
			},
		})
	}, 1200, 760)
	t.Cleanup(tt.Close)

	if !tt.HasText("PAGE:timetable") {
		t.Fatalf("expected timetable page, texts=%q", tt.Texts())
	}
	if !tt.HasText("课表") {
		t.Fatalf("expected desktop topbar route title, texts=%q", tt.Texts())
	}

	// Switch route via permanently collapsed sidebar click.
	if err := tt.Click("砺儒云"); err != nil {
		t.Fatalf("click 砺儒云: %v", err)
	}
	if active.Peek() != domain.RouteMoodle || !tt.HasText("PAGE:moodle") {
		t.Fatalf("route switch failed: active=%q texts=%q", active.Peek(), tt.Texts())
	}

	// Switch route via Ctrl+3 -> grades and Ctrl+, -> settings.
	tt.Key(ui.Cmd, ui.Key3)
	if active.Peek() != domain.RouteGrades {
		t.Fatalf("Ctrl+3 route = %q, want grades", active.Peek())
	}
	tt.Key(ui.Cmd, ui.KeyComma)
	if active.Peek() != domain.RouteSettings {
		t.Fatalf("Ctrl+, route = %q, want settings", active.Peek())
	}

	// Ctrl+B is removed (sidebar is permanently collapsed) and must be a safe no-op.
	tt.Key(ui.Cmd, ui.KeyB)
	if active.Peek() != domain.RouteSettings {
		t.Fatalf("Ctrl+B altered route to %q", active.Peek())
	}

	// Sync via Ctrl+R.
	tt.Key(ui.Cmd, ui.KeyR)
	if synced != 1 {
		t.Fatalf("Ctrl+R synced = %d, want 1", synced)
	}

	// Startup glass warmup timer completes cleanly after 120ms.
	tt.Advance(150 * time.Millisecond)

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}

func TestPortraitBottomTabsMapping(t *testing.T) {
	var picked []domain.Route
	items := portraitBottomNavItems(func(r domain.Route) {
		picked = append(picked, r)
	})

	if len(items) != 3 {
		t.Fatalf("portrait bottom nav count = %d, want 3", len(items))
	}
	want := []struct {
		icon  string
		label string
		route domain.Route
	}{
		{"calendar-days", "课表", domain.RouteTimetable},
		{"layout-grid", "功能", domain.RouteMoodle},
		{"user-round", "我的", domain.RouteSettings},
	}
	for i, w := range want {
		if items[i].Icon != w.icon || items[i].Label != w.label {
			t.Fatalf("tab %d = (%q, %q), want (%q, %q)", i, items[i].Icon, items[i].Label, w.icon, w.label)
		}
		items[i].OnClick()
		if picked[i] != w.route {
			t.Fatalf("tab %d click route = %q, want %q", i, picked[i], w.route)
		}
	}
}

func TestTopBarModesZeroDuplicateChrome(t *testing.T) {
	isVert := ui.NewSignal(true)
	showBack := ui.NewSignal(false)
	label := ui.NewSignal("课表")
	backed := 0
	synced := 0
	toggled := 0

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		TopBar(TopBarConfig{
			PageLabel:          label.Get,
			ShowBack:           showBack.Get,
			OnBack:             func() { backed++ },
			IsVertical:         isVert.Get,
			OnSync:             func() { synced++ },
			OnToggleWindowMode: func() { toggled++ },
		})
	}, 400, 120)
	t.Cleanup(tt.Close)

	// 1. Portrait Root: slim 34 DIP drag strip with zero page title, zero refresh, only window-mode toggle.
	if tt.HasText("课表") || tt.HasText("刷新") || tt.HasText("返回") {
		t.Fatalf("portrait root topbar leaked duplicate chrome: texts=%q", tt.Texts())
	}
	if err := tt.Click("切换标准窗口"); err != nil {
		t.Fatalf("click portrait root window-mode toggle: %v", err)
	}
	if toggled != 1 {
		t.Fatalf("toggled = %d, want 1", toggled)
	}

	// 2. Portrait Hub Sub-Page: Back + sub-page title + Refresh + window-mode toggle.
	label.Set("成绩与考试")
	showBack.Set(true)
	tt.Frame()
	if !tt.HasText("成绩与考试") || !tt.HasText("刷新") || !tt.HasText("切换标准窗口") {
		t.Fatalf("portrait sub-page topbar missing controls: texts=%q", tt.Texts())
	}
	if err := tt.Click("返回"); err != nil {
		t.Fatalf("click portrait sub-page back: %v", err)
	}
	if backed != 1 {
		t.Fatalf("backed = %d, want 1", backed)
	}

	// 3. Desktop Mode: route title + layout-sidebar toggle + Refresh.
	isVert.Set(false)
	showBack.Set(false)
	label.Set("课表")
	tt.Frame()
	if !tt.HasText("课表") || !tt.HasText("切换为纵向紧凑窗口") || !tt.HasText("刷新") {
		t.Fatalf("desktop topbar missing expected controls: texts=%q", tt.Texts())
	}
	if err := tt.Click("刷新"); err != nil {
		t.Fatalf("click desktop refresh: %v", err)
	}
	if synced != 1 {
		t.Fatalf("synced = %d, want 1", synced)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}

func TestAppShellPortraitZeroDuplicateChromeAndSubPages(t *testing.T) {
	active := ui.NewSignal(domain.RouteTimetable)
	compact := ui.NewSignal(false)
	hubSub := ui.NewSignal("")
	toggled := 0

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		AppShell(Config{
			ActiveRoute:        active,
			CompactVertical:    compact,
			HubSubPage:         hubSub,
			OnToggleWindowMode: func() { toggled++ },
			VerticalHubContent: func() {
				ui.Text("HUB_BENTO")
			},
			Content: func(r domain.Route) {
				ui.Text("PAGE:" + string(r))
			},
		})
	}, 400, 720)
	t.Cleanup(tt.Close)

	if !compact.Peek() {
		t.Fatal("expected CompactVertical true at 400 DIP")
	}
	if !tt.HasText("PAGE:timetable") {
		t.Fatalf("expected timetable content, texts=%q", tt.Texts())
	}
	// Portrait Root TopBar must NOT duplicate "课表" (only the bottom nav tab label exists once).
	if n := countExact(tt.Texts(), "课表"); n != 1 {
		t.Fatalf("expected 课表 once (bottom nav only), got %d in texts=%q", n, tt.Texts())
	}

	// Switch to 功能 tab -> shows VerticalHubContent with zero duplicate TopBar title.
	if err := tt.Click("功能"); err != nil {
		t.Fatalf("click 功能 tab: %v", err)
	}
	if active.Peek() != domain.RouteMoodle || !tt.HasText("HUB_BENTO") {
		t.Fatalf("expected Hub Bento, active=%q texts=%q", active.Peek(), tt.Texts())
	}
	if n := countExact(tt.Texts(), "功能"); n != 1 {
		t.Fatalf("expected 功能 once (bottom nav only), got %d in texts=%q", n, tt.Texts())
	}

	// Enter Hub sub-page: TopBar shows sub-page title, bottom nav hides cleanly, Escape returns to Hub Bento.
	hubSub.Set("grades")
	tt.Advance(250 * time.Millisecond)
	if !tt.HasText("成绩与考试") {
		t.Fatalf("expected sub-page title 成绩与考试, texts=%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(250 * time.Millisecond)
	if hubSub.Peek() != "" || !tt.HasText("HUB_BENTO") {
		t.Fatalf("Escape should exit Hub sub-page: hubSub=%q texts=%q", hubSub.Peek(), tt.Texts())
	}

	// Switch to 我的 tab -> RouteSettings with zero duplicate TopBar title.
	if err := tt.Click("我的"); err != nil {
		t.Fatalf("click 我的 tab: %v", err)
	}
	if active.Peek() != domain.RouteSettings || !tt.HasText("PAGE:settings") {
		t.Fatalf("expected settings page, active=%q texts=%q", active.Peek(), tt.Texts())
	}
	if tt.HasText("设置") {
		t.Fatalf("portrait root topbar duplicated 设置: texts=%q", tt.Texts())
	}
	if n := countExact(tt.Texts(), "我的"); n != 1 {
		t.Fatalf("expected 我的 once (bottom nav only), got %d in texts=%q", n, tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}

func TestAppShellResponsiveInspectorSync(t *testing.T) {
	active := ui.NewSignal(domain.RouteTimetable)
	compact := ui.NewSignal(false)
	inspectorOpen := ui.NewSignal(true)

	tt := ui.NewTester(func() {
		theme.ApplyTheme(domain.ThemeLight)
		AppShell(Config{
			ActiveRoute:     active,
			CompactVertical: compact,
			InspectorOpen:   inspectorOpen,
			InspectorTitle: func() string {
				return "课程详情"
			},
			InspectorContent: func() {
				ui.Text("INSPECTOR_BODY")
			},
			Content: func(r domain.Route) {
				ui.Text("MAIN_BODY")
			},
		})
	}, 1200, 760)
	t.Cleanup(tt.Close)

	if !tt.HasText("INSPECTOR_BODY") || compact.Peek() {
		t.Fatalf("expected docked inspector in desktop mode: compact=%v texts=%q", compact.Peek(), tt.Texts())
	}

	// Mid-width overlay (960 DIP).
	tt.Resize(960, 700)
	tt.Frame()
	if !tt.HasText("INSPECTOR_BODY") || compact.Peek() {
		t.Fatalf("expected overlay inspector at 960 DIP: compact=%v texts=%q", compact.Peek(), tt.Texts())
	}

	// Portrait full-screen overlay (400 DIP).
	tt.Resize(400, 720)
	tt.Frame()
	if !compact.Peek() || !tt.HasText("INSPECTOR_BODY") || !tt.HasText("课程详情") {
		t.Fatalf("expected portrait overlay inspector at 400 DIP: compact=%v texts=%q", compact.Peek(), tt.Texts())
	}

	// Escape closes inspector and syncs InspectorOpen signal immediately.
	tt.Key(0, ui.KeyEscape)
	if inspectorOpen.Peek() {
		t.Fatal("Escape should close responsive inspector and sync InspectorOpen")
	}

	// Widen back to desktop mode.
	tt.Resize(1200, 760)
	tt.Frame()
	if compact.Peek() {
		t.Fatal("expected CompactVertical false at 1200 DIP")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reads: %v", u)
	}
}
