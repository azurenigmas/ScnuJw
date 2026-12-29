package shell

import (
	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/widgets"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ResponsiveInspector renders:
//   - >= 1100 DIP: docked inset rounded card column below the full-width TopBar.
//   - 560..1099 DIP: slide-over rounded drawer cleanly clearing Windows caption buttons.
//   - < 560 DIP (portrait mode): full-screen pushed detail page over AmbientCanvas with a
//     frosted GlassPanel header and LEFT-aligned back button clearing native caption buttons.
func ResponsiveInspector(
	open *ui.Signal[bool],
	title func() string,
	winWidth func() float32,
	content func(),
) {
	c := ui.Current()
	tb := c.TitleBar()

	isDocked := func() bool {
		return open.Get() && winWidth() >= theme.InspectorBreakpoint
	}
	isMidOverlay := func() bool {
		w := winWidth()
		return open.Get() && w >= theme.VerticalBreakpoint && w < theme.InspectorBreakpoint
	}
	isVerticalPage := func() bool {
		return open.Get() && winWidth() < theme.VerticalBreakpoint
	}

	// 1. Docked inset third column (>= 1100 DIP), sitting cleanly below the full-width TopBar.
	ui.Show(isDocked, func() {
		ui.Box().Style(
			s.Width(theme.InspectorWidth+12),
			s.Height(s.Fill),
			s.Shrink(0),
			s.Padding(12, 12, 12, 0),
			ui.Animate(motion.DrawerSlide()),
			s.Enter(s.Opacity(0), s.X(14)),
			s.Exit(s.Opacity(0), s.X(14)),
		).Children(func() {
			ui.Column().
				Role(ui.RoleComplementary).
				Label(func() string {
					if title != nil && title() != "" {
						return title()
					}
					return "详情"
				}).
				Style(
					s.Width(s.Fill),
					s.Height(s.Fill),
					s.Radius(theme.RadiusLG),
					s.Background(theme.C.CardSurface),
					s.BorderWidth(1),
					s.BorderColor(theme.C.CardStroke),
					s.Shadow(s.BoxShadow{
						Y:     4,
						Blur:  18,
						Color: s.LightDark(s.RGBA(15, 23, 42, 0.05), s.RGBA(0, 0, 0, 0.28)),
					}),
					s.Overflow(s.Clip),
				).
				Children(func() {
					inspectorHeaderDocked(title, func() { open.Set(false) })
					ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(12, theme.ScrollbarSafeInset, 16, 16)).
						Children(func() {
							if content != nil {
								content()
							}
						})
				})
		})
	})

	// 2. Medium window slide-over drawer (560..1099 DIP) clearing top Windows caption bar.
	ui.Show(isMidOverlay, func() {
		ui.Overlay(func() {
			ui.Box().
				Style(
					s.Position(s.Absolute),
					s.Top(0),
					s.Right(0),
					s.Bottom(0),
					s.Left(0),
					s.Background(theme.C.PanelDim),
					s.Align(s.Stretch),
					s.Justify(s.End),
					s.Direction(s.Horizontal),
					s.Dynamic(func() s.Attr {
						topPad := max(float32(10), tb.Get().Height+6)
						return s.Padding(topPad, 10, 10, 10)
					}),
					ui.Animate(motion.DrawerSlide()),
					s.Enter(s.Opacity(0)),
					s.Exit(s.Opacity(0)),
				).
				Children(func() {
					ui.Column().
						Role(ui.RoleDialog).
						Label(func() string {
							if title != nil && title() != "" {
								return title()
							}
							return "详情"
						}).
						Style(
							s.Width(theme.InspectorWidth),
							s.MaxWidth(s.Percent(94)),
							s.Height(s.Fill),
							s.Radius(theme.RadiusLG),
							s.Background(theme.C.CardSurface),
							s.BorderWidth(1),
							s.BorderColor(theme.C.CardStroke),
							s.Shadow(s.BoxShadow{X: -6, Y: 8, Blur: 28, Color: s.RGBA(0, 0, 0, 0.18)}),
							s.Overflow(s.Clip),
							ui.Animate(motion.DrawerSlide()),
							s.Enter(s.Opacity(0), s.X(32)),
							s.Exit(s.Opacity(0), s.X(32)),
						).
						OnPressOutside(func() { open.Set(false) }).
						OverlayShortcut(0, ui.KeyEscape, func() { open.Set(false) }).
						Children(func() {
							inspectorHeaderDocked(title, func() { open.Set(false) })
							ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(12, theme.ScrollbarSafeInset, 16, 16)).
								Children(func() {
									if content != nil {
										content()
									}
								})
						})
				})
		})
	})

	// 3. Portrait mode (< 560 DIP): full-screen pushed detail page backed by AmbientCanvas
	//    with a frosted GlassPanel header and LEFT back button clearing native caption buttons.
	ui.Show(isVerticalPage, func() {
		ui.Overlay(func() {
			ui.Box().
				Role(ui.RoleDialog).
				Label(func() string {
					if title != nil && title() != "" {
						return title()
					}
					return "详情"
				}).
				Style(
					s.Position(s.Absolute),
					s.Top(0),
					s.Right(0),
					s.Bottom(0),
					s.Left(0),
					s.Overflow(s.Clip),
					ui.Animate(motion.DrawerSlide()),
					s.Enter(s.Opacity(0), s.Y(22)),
					s.Exit(s.Opacity(0), s.Y(22)),
				).
				OverlayShortcut(0, ui.KeyEscape, func() { open.Set(false) }).
				Children(func() {
					widgets.AmbientCanvas(func() {
						ui.Column().Style(
							s.Width(s.Fill),
							s.Height(s.Fill),
							s.Overflow(s.Clip),
						).Children(func() {
							// Frosted header clears native Windows caption buttons on the right and places Back on the LEFT.
							ui.Row().
								DragWindow().
								Style(
									s.Width(s.Fill),
									s.Height(theme.TopBarHeight),
									s.Shrink(0),
									s.Align(s.Center),
									s.Gap(6),
									s.Background(theme.C.GlassPanel),
									s.BorderWidth(s.Pad(0, 0, 1, 0)),
									s.BorderColor(theme.C.HairlineSoft),
									s.Dynamic(func() s.Attr {
										padRight := max(float32(14), tb.Get().Right+8)
										return s.Padding(0, padRight, 0, 10)
									}),
								).Children(func() {
								widgets.IconButton("chevron-left", "返回 (Esc)", func() { open.Set(false) })
								ui.Text(func() string {
									if title != nil && title() != "" {
										return title()
									}
									return "详情"
								}).Style(
									s.FontSize(14),
									s.FontWeight(s.Semibold),
									s.TextColor(theme.C.TextPrimary),
									s.Grow(1),
									s.MinWidth(0),
									s.SingleLine(true),
									s.Ellipsis("…"),
								)
							})

							ui.ScrollView().Style(
								s.Grow(1),
								s.MinHeight(0),
								s.Width(s.Fill),
								s.Padding(14, 16, 28, 16),
							).Children(func() {
								if content != nil {
									content()
								}
							})
						})
					})
				})
		})
	})
}

func inspectorHeaderDocked(title func() string, onClose func()) {
	ui.Row().Style(
		s.Height(46),
		s.Width(s.Fill),
		s.Padding(0, 10, 0, 16),
		s.Align(s.Center),
		s.Gap(8),
		s.BorderWidth(s.Pad(0, 0, 1, 0)),
		s.BorderColor(theme.C.HairlineSoft),
		s.Shrink(0),
	).Children(func() {
		ui.Text(func() string {
			if title != nil && title() != "" {
				return title()
			}
			return "详情"
		}).Style(
			s.FontSize(14),
			s.FontWeight(s.Semibold),
			s.TextColor(theme.C.TextPrimary),
			s.Grow(1),
			s.MinWidth(0),
			s.SingleLine(true),
			s.Ellipsis("…"),
		)
		widgets.IconButton("x", "关闭 (Esc)", onClose)
	})
}
