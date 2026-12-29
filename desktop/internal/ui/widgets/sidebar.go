package widgets

import (
	"fmt"

	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// NavItem describes a single destination inside the permanent Muse-style sidebar rail.
type NavItem struct {
	ID         string
	Label      string
	Icon       string
	Shortcut   string
	BadgeCount func() int
	BadgeDot   func() bool
}

// SidebarConfig configures the permanently collapsed 70 DIP Muse-style navigation rail.
type SidebarConfig struct {
	ActiveID   *ui.Signal[string]
	Items      []NavItem
	OnSelect   func(id string)
	OnSettings func()
}

// Sidebar renders the permanent 70 DIP Muse-desktop-style navigation rail:
//   - 26 DIP centered brand emblem (non-clickable, drag-friendly)
//   - 46x46 Radius-12 hit targets with 21 DIP icons
//   - Spring active capsule (SpringLiquidPill) + spring hover glide pill (SpringSidebarHover)
//   - Icon micro-scale (1.06 hover / 0.94 press) + active icons.Duotone swap
//   - Right-side tooltips ("Label · Shortcut")
//   - Fixed collapsed corner badges for BadgeCount > 0 and BadgeDot
func Sidebar(cfg SidebarConfig) ui.Element {
	total := len(cfg.Items) + 1
	itemIDs := make([]string, 0, total)
	itemEls := make([]ui.Element, 0, total)

	for _, it := range cfg.Items {
		itemIDs = append(itemIDs, it.ID)
	}
	itemIDs = append(itemIDs, "settings")

	activeIndex := func() int {
		if cfg.ActiveID == nil {
			return -1
		}
		id := cfg.ActiveID.Get()
		for i, k := range itemIDs {
			if k == id {
				return i
			}
		}
		return -1
	}

	hoveredIdx := ui.NewSignal(-1)
	hoverAlpha := ui.NewAnimated(0, motion.SpringMicro)

	var root ui.Element
	root = ui.Column().
		Ref(&root).
		Role(ui.RoleNavigation).
		Label("主导航").
		Style(
			s.Width(theme.SidebarRailWidth),
			s.Height(s.Fill),
			s.Shrink(0),
			s.Align(s.Center),
			s.Padding(12, 0, 14, 0),
			s.Gap(6),
			s.Background(theme.C.GlassPanel),
			s.BorderWidth(s.Pad(0, 1, 0, 0)),
			s.BorderColor(theme.C.Hairline),
		)

	activeTracker := newSlidingTrack(activeIndex, motion.SpringLiquidPill, func() {
		root.Repaint()
	})
	hoverTracker := newSlidingTrack(hoveredIdx.Get, motion.SpringSidebarHover, func() {
		root.Repaint()
	})

	// Drive hover pill opacity and clean re-entry snapping without paint-phase mutations.
	firstHover := true
	ui.Watch(hoveredIdx.Get, func(next, prev int) {
		if firstHover {
			firstHover = false
			return
		}
		if next < 0 {
			hoverAlpha.Set(0)
			root.Repaint()
			return
		}
		if prev < 0 && hoverAlpha.Peek() < 0.05 {
			hoverTracker.resetSnap()
		}
		hoverAlpha.Set(1)
		root.Repaint()
	})

	root.Draw(func(p *ui.Painter, r ui.Rect) {
		gb := root.LayoutBounds()

		// 1. Muse hover glide pill (sits beneath active capsule).
		a := hoverAlpha.Peek()
		if !hoverAlpha.Settled() {
			p.AnimationFrame()
		}
		if a > 0.005 {
			hIdx := hoverTracker.targetIdx
			if hIdx >= 0 && hIdx < len(itemEls) {
				if hRect, ok := hoverTracker.resolve(p, gb, itemEls[hIdx].LayoutBounds()); ok {
					drawRect := ui.Rect{
						X: r.X + (hRect.X - gb.X),
						Y: r.Y + (hRect.Y - gb.Y),
						W: hRect.W,
						H: hRect.H,
					}
					p.Fill(drawRect, p.Theme().Resolve(theme.C.GlassControl).Alpha(a), theme.RadiusMD)
				}
			}
		}

		// 2. Active spring capsule.
		aIdx := activeTracker.targetIdx
		if aIdx >= 0 && aIdx < len(itemEls) {
			if aRect, ok := activeTracker.resolve(p, gb, itemEls[aIdx].LayoutBounds()); ok {
				drawRect := ui.Rect{
					X: r.X + (aRect.X - gb.X),
					Y: r.Y + (aRect.Y - gb.Y),
					W: aRect.W,
					H: aRect.H,
				}
				p.Fill(drawRect, p.Theme().Resolve(theme.C.NavPillBg), theme.RadiusMD)
			}
		}
	})

	renderItem := func(idx int, item NavItem, onTrigger func()) ui.Element {
		isActive := func() bool {
			return cfg.ActiveID != nil && cfg.ActiveID.Get() == item.ID
		}
		isActivePeek := func() bool {
			return cfg.ActiveID != nil && cfg.ActiveID.Peek() == item.ID
		}

		scaleAnim := ui.NewAnimated(1.0, motion.SpringMicro)
		hovered := false
		pressed := false

		updateScale := func() {
			switch {
			case pressed:
				scaleAnim.Animate(0.94, motion.SpringPressFirm)
			case hovered && !isActivePeek():
				scaleAnim.Animate(1.06, motion.SpringMicro)
			default:
				scaleAnim.Animate(1.0, motion.SpringMicro)
			}
		}

		tip := item.Label
		if item.Shortcut != "" {
			tip = item.Label + " · " + item.Shortcut
		}

		btn := ui.Box().
			Role(ui.RoleButton).
			Focusable().
			Label(item.Label).
			Tooltip(tip).
			TooltipPlacement(ui.Placement{
				Side:   ui.SideRight,
				Align:  s.Center,
				Offset: 8,
			}).
			Style(
				s.Size(46),
				s.Shrink(0),
				s.Radius(theme.RadiusMD),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.Dynamic(func() s.Attr {
					if isActive() {
						return s.TextColor(theme.C.NavActiveIcon)
					}
					return s.TextColor(theme.C.NavInactiveIcon)
				}),
				ui.Animate(motion.CardHover()),
			).
			OnHover(func(in bool) {
				hovered = in
				if in {
					hoveredIdx.Set(idx)
				} else if hoveredIdx.Peek() == idx {
					hoveredIdx.Set(-1)
				}
				updateScale()
			}).
			OnPress(func(down bool) {
				pressed = down
				updateScale()
			}).
			OnClick(func() {
				if cfg.ActiveID != nil {
					cfg.ActiveID.Set(item.ID)
				}
				if onTrigger != nil {
					onTrigger()
				}
			})

		btn.Children(func() {
			ui.Box().Style(
				s.Size(21),
				s.Align(s.Center),
				s.Justify(s.Center),
				ui.LivePose(ui.AnimatedPose{Scale: scaleAnim}),
			).Children(func() {
				ui.Show(isActive, func() {
					ui.Icon(icons.Duotone(item.Icon)).Style(s.Size(21))
				}, func() {
					ui.Icon(icons.Line(item.Icon)).Style(s.Size(21))
				})
			})

			showCount := func() bool {
				return item.BadgeCount != nil && item.BadgeCount() > 0
			}
			if item.BadgeCount != nil {
				ui.Show(showCount, func() {
					ui.Box().
						IgnoreInput(true).
						Style(
							s.Position(s.Absolute),
							s.Top(3),
							s.Right(2),
							s.MinWidth(16),
							s.Height(16),
							s.Padding(0, 4),
							s.Radius(8),
							s.Background(theme.C.UrgentAccent),
							s.Align(s.Center),
							s.Justify(s.Center),
						).Children(func() {
						ui.Text(func() string {
							cnt := item.BadgeCount()
							if cnt <= 0 {
								return ""
							}
							if cnt > 99 {
								return "99+"
							}
							return fmt.Sprintf("%d", cnt)
						}).Style(
							s.FontSize(9.5),
							s.FontWeight(s.Semibold),
							s.TextColor(s.RGB(255, 255, 255)),
							theme.Tabular(),
						)
					})
				})
			}
			if item.BadgeDot != nil {
				ui.Show(func() bool { return !showCount() && item.BadgeDot() }, func() {
					ui.Box().
						IgnoreInput(true).
						Style(
							s.Position(s.Absolute),
							s.Top(6),
							s.Right(6),
							s.Size(7),
							s.Radius(3.5),
							s.Background(theme.C.UrgentAccent),
						)
				})
			}
		})

		return btn
	}

	root.Children(func() {
		// Top centered brand mark (non-clickable emblem, drag-friendly).
		ui.Box().
			DragWindow().
			Style(
				s.Size(38),
				s.Shrink(0),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.MarginBottom(4),
			).Children(func() {
			ui.Image(icons.BrandMark()).Fit(ui.Contain).Style(s.Size(26))
		})

		// Primary destinations.
		ui.Column().
			Style(
				s.Grow(1),
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(6),
				s.Padding(2, 0),
			).
			Children(func() {
				for i, it := range cfg.Items {
					item := it
					el := renderItem(i, item, func() {
						if cfg.OnSelect != nil {
							cfg.OnSelect(item.ID)
						}
					})
					itemEls = append(itemEls, el)
				}
			})

		// Divider above consolidated bottom Settings entry.
		ui.Box().Style(s.Height(1), s.Width(32), s.Background(theme.C.Hairline), s.Margin(4, 0))

		// Bottom Settings entry.
		settingsIdx := len(cfg.Items)
		settingsEl := renderItem(
			settingsIdx,
			NavItem{
				ID:       "settings",
				Label:    "设置",
				Icon:     "settings",
				Shortcut: "Ctrl+,",
			},
			func() {
				if cfg.OnSettings != nil {
					cfg.OnSettings()
				} else if cfg.OnSelect != nil {
					cfg.OnSelect("settings")
				}
			},
		)
		itemEls = append(itemEls, settingsEl)
	})

	return root
}
