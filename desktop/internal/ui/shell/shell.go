package shell

import (
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/widgets"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// RouteMeta defines navigation metadata for a top-level route.
type RouteMeta struct {
	Route    domain.Route
	Icon     string // Kubai icon name
	Label    string
	Shortcut string
}

// PrimaryRoutes returns the 5 top-level sidebar routes in shortcut order (Ctrl+1..5).
func PrimaryRoutes() []RouteMeta {
	return []RouteMeta{
		{Route: domain.RouteTimetable, Icon: "calendar-days", Label: "课表", Shortcut: "Ctrl+1"},
		{Route: domain.RouteMoodle, Icon: "book-open", Label: "砺儒云", Shortcut: "Ctrl+2"},
		{Route: domain.RouteGrades, Icon: "chart-column-increasing", Label: "成绩与考试", Shortcut: "Ctrl+3"},
		{Route: domain.RouteTools, Icon: "toolbox", Label: "教务", Shortcut: "Ctrl+4"},
		{Route: domain.RoutePlugins, Icon: "puzzle", Label: "插件", Shortcut: "Ctrl+5"},
	}
}

// RouteMetaFor looks up icon/label metadata for any domain.Route.
func RouteMetaFor(r domain.Route) RouteMeta {
	for _, m := range PrimaryRoutes() {
		if m.Route == r {
			return m
		}
	}
	if r == domain.RouteSettings {
		return RouteMeta{Route: r, Icon: "settings", Label: "设置", Shortcut: "Ctrl+,"}
	}
	return RouteMeta{Route: r, Icon: "calendar-days", Label: "ScnuJw"}
}

// Config configures the main AppShell window layout.
type Config struct {
	ActiveRoute     *ui.Signal[domain.Route]
	CompactVertical *ui.Signal[bool]
	HubSubPage      *ui.Signal[string]

	// Optional reactive badges & status.
	Syncing     func() bool
	MoodleBadge func() int
	InboxBadge  func() int

	// Actions.
	OnSync             func()
	OnToggleWindowMode func()

	// Main page slot (desktop mode and portrait sub-pages).
	Content func(route domain.Route)
	// Portrait Hub Bento home slot (Android-aligned 功能 tab).
	VerticalHubContent func()

	// Optional responsive third column / overlay drawer.
	// Shared signal so TimetablePage reacts immediately when the docked inspector opens/closes.
	InspectorOpen    *ui.Signal[bool]
	InspectorTitle   func() string
	InspectorContent func()
}

// AppShell composes the AmbientCanvas backdrop, permanently collapsed Sidebar (desktop)
// or persistent Android-aligned FloatingBottomNav + Bento Hub (portrait), adaptive TopBar,
// fixed-viewport main page slot, responsive Inspector, and ToastViewport.
func AppShell(cfg Config) ui.Element {
	c := ui.Current()
	winSize := c.Size()

	activeRoute := cfg.ActiveRoute
	if activeRoute == nil {
		activeRoute = ui.NewSignal(domain.RouteTimetable)
	}
	inspectorOpen := cfg.InspectorOpen
	if inspectorOpen == nil {
		inspectorOpen = ui.NewSignal(false)
	}
	compactVertical := cfg.CompactVertical
	if compactVertical == nil {
		compactVertical = ui.NewSignal(false)
	}
	hubSub := cfg.HubSubPage
	if hubSub == nil {
		hubSub = ui.NewSignal("")
	}

	activeID := ui.NewSignal(string(activeRoute.Peek()))
	ui.Watch(activeRoute.Get, func(r, _ domain.Route) {
		activeID.Set(string(r))
	})

	isVertical := func() bool {
		w := winSize.Get().Width
		return w > 0 && w < theme.VerticalBreakpoint
	}
	applyWidth := func(w float32) {
		if w <= 0 {
			return
		}
		vert := w < theme.VerticalBreakpoint
		if compactVertical.Peek() != vert {
			compactVertical.Set(vert)
		}
	}
	applyWidth(winSize.Peek().Width)
	ui.Watch(winSize.Get, func(sz, _ ui.Size) {
		applyWidth(sz.Width)
	})

	// Determine whether we are currently inside a portrait Hub sub-page.
	inHubSubPage := func() bool {
		if !isVertical() {
			return false
		}
		r := activeRoute.Get()
		return r != domain.RouteTimetable && r != domain.RouteSettings && hubSub.Get() != ""
	}

	// Persistent bottom nav visibility animation (never tears down FloatingBottomNav).
	navHidden := ui.NewAnimated(0, motion.SpringSpatial)
	navHiddenInit := false
	ui.Watch(inHubSubPage, func(hidden, _ bool) {
		target := float32(0)
		if hidden {
			target = 1
		}
		if !navHiddenInit {
			navHiddenInit = true
			navHidden.Jump(target)
			return
		}
		navHidden.Set(target)
	})

	// Startup D3D11 glass shader warmup: compile pipeline on mount, unmount after 120ms.
	warming := ui.NewSignal(true)
	c.After(120*time.Millisecond, func() {
		warming.Set(false)
	})

	goRoute := func(r domain.Route) {
		activeRoute.Set(r)
	}

	// Global keyboard shortcuts (Ctrl+R, Ctrl+1..5, Ctrl+,, Esc).
	ui.Shortcut(ui.Cmd, ui.KeyR, func() {
		if cfg.OnSync != nil {
			cfg.OnSync()
		}
	})
	ui.Shortcut(ui.Cmd, ui.KeyComma, func() { goRoute(domain.RouteSettings) })
	primaries := PrimaryRoutes()
	digitKeys := []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5}
	for i, k := range digitKeys {
		r := primaries[i].Route
		ui.Shortcut(ui.Cmd, k, func() { goRoute(r) })
	}
	ui.Shortcut(0, ui.KeyEscape, func() {
		if inspectorOpen.Peek() {
			inspectorOpen.Set(false)
		} else if isVertical() && hubSub.Peek() != "" {
			hubSub.Set("")
		}
	})

	// Build flat collapsed sidebar items from PrimaryRoutes.
	navItems := make([]widgets.NavItem, 0, len(primaries))
	for _, m := range primaries {
		item := widgets.NavItem{
			ID:       string(m.Route),
			Icon:     m.Icon,
			Label:    m.Label,
			Shortcut: m.Shortcut,
		}
		switch m.Route {
		case domain.RouteMoodle:
			item.BadgeCount = cfg.MoodleBadge
		case domain.RouteTools:
			item.BadgeCount = cfg.InboxBadge
		}
		navItems = append(navItems, item)
	}

	// Custom No.016 Toast viewport floating top-center below the TopBar.
	ui.ToastViewportBase(func(v ui.Element) {
		v.Style(
			s.Position(s.Absolute),
			s.Top(theme.TopBarHeight+10),
			s.Left(0),
			s.Right(0),
			s.Align(s.Center),
			s.Gap(8),
		)
	}, func(t ui.ToastParts) {
		isErr := t.Type == "error"
		bg := theme.C.CardSurface
		fg := theme.C.TextPrimary
		bd := theme.C.ChipBorder
		if isErr {
			bg = theme.C.Danger
			fg = theme.C.OnInk
			bd = theme.C.Danger
		}
		t.Root.Style(
			s.Direction(s.Horizontal),
			s.Align(s.Center),
			s.Gap(10),
			s.Height(40),
			s.Padding(0, 12),
			s.Radius(theme.RadiusLG),
			s.Background(bg),
			s.TextColor(fg),
			s.BorderWidth(1),
			s.BorderColor(bd),
			s.Shadow(
				s.BoxShadow{Y: 16, Blur: 36, Color: s.LightDark(s.RGBA(15, 23, 42, 0.08), s.RGBA(0, 0, 0, 0.36))},
				s.BoxShadow{Y: 3, Blur: 10, Color: s.LightDark(s.RGBA(15, 23, 42, 0.05), s.RGBA(0, 0, 0, 0.24))},
			),
			ui.Animate(motion.ToastTransition()),
			s.Enter(s.Opacity(0), s.Y(-10), s.Scale(0.96)),
			s.Exit(s.Opacity(0), s.Y(-6)),
		)
		ui.Text(t.Title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.NoWrap(true))
		if t.Description != "" {
			ui.Text(t.Description).Style(s.FontSize(12), s.Opacity(0.75), s.NoWrap(true))
		}
		if t.Action != "" {
			t.ActionButton().Style(
				s.Height(26),
				s.Padding(0, 10),
				s.Radius(10),
				s.Background(theme.C.GlassControl),
				s.FontSize(12),
				s.FontWeight(s.Semibold),
				s.Cursor(s.CursorPointer),
			).Children(func() {
				ui.Text(t.Action).Style(s.NoWrap(true))
			})
		}
	})

	topBarLabel := func() string {
		if isVertical() {
			if sub := hubSub.Get(); sub != "" {
				return hubSubTitle(sub)
			}
			return ""
		}
		return RouteMetaFor(activeRoute.Get()).Label
	}

	currentBottomTab := func() int {
		switch activeRoute.Get() {
		case domain.RouteTimetable:
			return 0
		case domain.RouteSettings:
			return 2
		default:
			return 1
		}
	}

	bottomNavItems := portraitBottomNavItems(func(r domain.Route) {
		hubSub.Set("")
		activeRoute.Set(r)
	})

	return widgets.AmbientCanvas(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Overflow(s.Clip),
		).Children(func() {
			// Startup D3D11 glass shader warmup box.
			ui.Show(warming.Get, func() {
				ui.Box().
					IgnoreInput(true).
					AccessHidden(true).
					Style(
						s.Position(s.Absolute),
						s.Top(0),
						s.Left(0),
						s.Size(1),
						s.Opacity(0.01),
						s.Overflow(s.Clip),
					).
					Material(glass.Glass{})
			})

			// Desktop left sidebar (permanently collapsed rail, hidden in portrait mode).
			ui.Show(func() bool { return !isVertical() }, func() {
				widgets.Sidebar(widgets.SidebarConfig{
					ActiveID:   activeID,
					Items:      navItems,
					OnSelect:   func(id string) { goRoute(domain.Route(id)) },
					OnSettings: func() { goRoute(domain.RouteSettings) },
				})
			})

			// Right workspace column: TopBar on top, followed by [Page Viewport | Docked Inspector].
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.Overflow(s.Clip)).Children(func() {
				TopBar(TopBarConfig{
					PageLabel:          topBarLabel,
					ShowBack:           inHubSubPage,
					OnBack:             func() { hubSub.Set("") },
					Syncing:            cfg.Syncing,
					IsVertical:         isVertical,
					OnSync:             cfg.OnSync,
					OnToggleWindowMode: cfg.OnToggleWindowMode,
				})

				// Main workspace row: fixed-height page viewport + optional docked right inspector.
				ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Overflow(s.Clip)).Children(func() {
					ui.Box().Style(
						s.Grow(1),
						s.Height(s.Fill),
						s.MinWidth(0),
						s.MinHeight(0),
						s.Overflow(s.Clip),
						s.Dynamic(func() s.Attr {
							if isVertical() && !inHubSubPage() {
								return s.Padding(0, 0, 78, 0)
							}
							return s.Padding(0)
						}),
					).Children(func() {
						ui.Dynamic(func() {
							r := activeRoute.Get()
							if isVertical() && r != domain.RouteTimetable && r != domain.RouteSettings && hubSub.Get() == "" && cfg.VerticalHubContent != nil {
								cfg.VerticalHubContent()
								return
							}
							if cfg.Content != nil {
								cfg.Content(r)
							}
						})
					})

					ResponsiveInspector(inspectorOpen, cfg.InspectorTitle, func() float32 {
						return winSize.Get().Width
					}, cfg.InspectorContent)
				})
			})

			// Persistent Portrait floating Android 1:1 bottom pill navigation bar (课表 / 功能 / 我的).
			// Kept mounted across Hub sub-pages and animated smoothly via LivePose + Opacity + IgnoreInput.
			ui.Show(isVertical, func() {
				ui.Row().
					IgnoreInput(inHubSubPage).
					AccessHidden(inHubSubPage).
					Style(
						s.Position(s.Absolute),
						s.Bottom(14),
						s.Left(0),
						s.Right(0),
						s.Justify(s.Center),
						ui.LivePose(func() s.Transform {
							return s.Transform{Y: 96 * navHidden.Get()}
						}),
						s.Dynamic(func() s.Attr {
							op := 1 - navHidden.Get()
							if op < 0 {
								op = 0
							} else if op > 1 {
								op = 1
							}
							return s.Opacity(op)
						}),
					).
					Children(func() {
						widgets.FloatingBottomNav(currentBottomTab, bottomNavItems)
					})
			})
		})
	})
}

func portraitBottomNavItems(onSelect func(domain.Route)) []widgets.BottomNavItem {
	return []widgets.BottomNavItem{
		{
			Icon:  "calendar-days",
			Label: "课表",
			OnClick: func() {
				onSelect(domain.RouteTimetable)
			},
		},
		{
			Icon:  "layout-grid",
			Label: "功能",
			OnClick: func() {
				onSelect(domain.RouteMoodle)
			},
		},
		{
			Icon:  "user-round",
			Label: "我的",
			OnClick: func() {
				onSelect(domain.RouteSettings)
			},
		},
	}
}

func hubSubTitle(sub string) string {
	switch sub {
	case "moodle":
		return "砺儒云"
	case "grades":
		return "成绩与考试"
	case "exams":
		return "考试安排"
	case "academic":
		return "学业进度"
	case "cert":
		return "电子证明"
	case "textbooks":
		return "教材信息"
	case "inbox":
		return "收件箱"
	case "eval":
		return "教学评价"
	case "plugins":
		return "砺儒云 MCP"
	default:
		return "功能"
	}
}
