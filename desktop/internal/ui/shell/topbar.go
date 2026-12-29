package shell

import (
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/widgets"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TopBarConfig configures the adaptive drag-capable window top bar.
type TopBarConfig struct {
	PageLabel          func() string // route title (desktop) or sub-page title (portrait Hub sub-pages)
	ShowBack           func() bool   // true on portrait Hub sub-pages
	OnBack             func()
	Syncing            func() bool
	IsVertical         func() bool
	OnSync             func()
	OnToggleWindowMode func()
}

// TopBar renders three adaptive top-bar modes clearing Windows caption buttons:
//   - Portrait Root Pages: transparent drag strip matching native caption height (44 DIP) with only the window-mode button.
//   - Portrait Hub Sub-Pages: 44 DIP translucent frosted bar with left Back + title and right Refresh + window-mode.
//   - Desktop Mode: clean 44 DIP drag bar with minimal route title (no duplicate icon) and right window-mode + Refresh.
func TopBar(cfg TopBarConfig) ui.Element {
	c := ui.Current()
	tb := c.TitleBar()

	isVert := func() bool {
		return cfg.IsVertical != nil && cfg.IsVertical()
	}
	showBack := func() bool {
		return cfg.ShowBack != nil && cfg.ShowBack()
	}
	isPortraitRoot := func() bool {
		return isVert() && !showBack()
	}
	isPortraitSub := func() bool {
		return isVert() && showBack()
	}

	bar := ui.Row().
		DragWindow().
		Style(
			s.Width(s.Fill),
			s.Shrink(0),
			s.Align(s.Center),
			s.Gap(8),
			s.Dynamic(func() s.Attr {
				b := tb.Get()
				barH := max(theme.TopBarHeight, b.Height)
				padRight := max(float32(12), b.Right+8)
				if isPortraitRoot() {
					return s.Of(
						s.Height(barH),
						s.Padding(0, padRight, 0, 12),
					)
				}
				if isPortraitSub() {
					return s.Of(
						s.Height(barH),
						s.Padding(0, padRight, 0, 10),
						s.Background(theme.C.GlassPanel),
						s.BorderWidth(s.Pad(0, 0, 1, 0)),
						s.BorderColor(theme.C.HairlineSoft),
					)
				}
				return s.Of(
					s.Height(barH),
					s.Padding(0, padRight, 0, 16),
					s.BorderWidth(s.Pad(0, 0, 1, 0)),
					s.BorderColor(theme.C.HairlineSoft),
				)
			}),
		)

	bar.Children(func() {
		// Left: hidden on Portrait Root (each portrait page renders its own Android 1:1 header);
		// shows Back + sub-page title on Portrait Hub sub-pages; shows minimal route title on Desktop.
		ui.Show(func() bool { return !isPortraitRoot() }, func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0), s.Shrink(1)).Children(func() {
				ui.Show(showBack, func() {
					widgets.IconButton("chevron-left", "返回", cfg.OnBack)
				})
				ui.Text(func() string {
					if cfg.PageLabel != nil {
						return cfg.PageLabel()
					}
					return ""
				}).Style(
					s.FontSize(13.5),
					s.FontWeight(s.Semibold),
					s.TextColor(theme.C.TextPrimary),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
			})
		})

		ui.Spacer()

		// Right controls clearing native Windows caption buttons:
		//   - Portrait Root: only `monitor` window-mode switch.
		//   - Portrait Hub Sub-Page: `rotate-cw` refresh + `monitor` window-mode switch.
		//   - Desktop Mode: `layout-sidebar` window-mode switch + `rotate-cw` manual sync.
		ui.Row().Style(s.Align(s.Center), s.Gap(2), s.Shrink(0)).Children(func() {
			ui.Show(isVert, func() {
				ui.Show(showBack, func() {
					widgets.IconButtonWith(widgets.IconButtonOptions{
						Icon:     "rotate-cw",
						Tooltip:  "手动刷新 (Ctrl+R)",
						Label:    "刷新",
						Variant:  widgets.VariantGhost,
						Size:     widgets.SizeSM,
						Spinning: cfg.Syncing,
					}, cfg.OnSync)
				})
				if cfg.OnToggleWindowMode != nil {
					widgets.IconButton("monitor", "切换标准窗口", cfg.OnToggleWindowMode)
				}
			}, func() {
				if cfg.OnToggleWindowMode != nil {
					widgets.IconButton("layout-sidebar", "切换为纵向紧凑窗口", cfg.OnToggleWindowMode)
				}
				widgets.IconButtonWith(widgets.IconButtonOptions{
					Icon:     "rotate-cw",
					Tooltip:  "手动刷新 (Ctrl+R)",
					Label:    "刷新",
					Variant:  widgets.VariantGhost,
					Size:     widgets.SizeSM,
					Spinning: cfg.Syncing,
				}, cfg.OnSync)
			})
		})
	})

	return bar
}
