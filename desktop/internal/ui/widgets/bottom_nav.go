package widgets

import (
	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// BottomNavItem defines one tab inside the Android-aligned floating bottom pill bar.
type BottomNavItem struct {
	Icon    string
	Label   string
	OnClick func()
}

const (
	bottomNavPad   float32 = 5
	bottomNavGap   float32 = 6
	bottomNavTabW  float32 = 68
	bottomNavTabH  float32 = 48
	bottomNavH     float32 = 58
	bottomNavIconS float32 = 22
)

// FloatingBottomNav renders a 1:1 Android LiquidGlassBottomBar:
// 226x58 DIP (for 3 tabs), 5 DIP pad, 68x48 DIP tabs, 6 DIP gap, Interactive glass +
// 1px RimHighlight border, SpringLiquidPill capsule with velocity squash-and-stretch,
// and Line <-> Duotone icon crossfade + 1.00 -> 1.05 scale.
func FloatingBottomNav(selectedIndex func() int, items []BottomNavItem) ui.Element {
	initIdx := 0
	if selectedIndex != nil {
		initIdx = ui.Untrack(selectedIndex)
		if initIdx < 0 {
			initIdx = 0
		}
	}
	posAnim := ui.NewAnimated(float32(initIdx), motion.SpringLiquidPill)

	barW := float32(226)
	if len(items) > 0 {
		barW = bottomNavPad*2 + bottomNavTabW*float32(len(items)) + bottomNavGap*float32(len(items)-1)
	}

	var bar ui.Element
	bar = ui.Row().
		Ref(&bar).
		Role(ui.RoleNavigation).
		Label("底部导航").
		Style(
			s.Width(barW),
			s.Height(bottomNavH),
			s.Padding(bottomNavPad),
			s.Gap(bottomNavGap),
			s.Radius(bottomNavH/2),
			s.Align(s.Center),
			s.BorderWidth(1),
			s.BorderColor(theme.C.RimHighlight),
			s.Shadow(
				s.BoxShadow{
					Y:     12,
					Blur:  32,
					Color: s.LightDark(s.RGBA(15, 23, 42, 0.14), s.RGBA(0, 0, 0, 0.48)),
				},
			),
		).
		Material(glass.Glass{Interactive: true})

	if selectedIndex != nil {
		first := true
		ui.Watch(selectedIndex, func(next, prev int) {
			if first {
				first = false
				return
			}
			if next == prev || next < 0 || next >= len(items) {
				return
			}
			posAnim.Set(float32(next))
			bar.Repaint()
		})
	}

	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		if len(items) == 0 {
			return
		}
		pos := posAnim.Peek()
		vel := posAnim.Velocity()
		if !posAnim.Settled() {
			p.AnimationFrame()
		}
		if vel < 0 {
			vel = -vel
		}
		stretchX := min(float32(0.12), vel*0.024)
		scaleY := 1 - stretchX*0.16

		baseX := r.X + bottomNavPad + pos*(bottomNavTabW+bottomNavGap)
		baseY := r.Y + bottomNavPad
		w := bottomNavTabW * (1 + stretchX)
		h := bottomNavTabH * scaleY
		pill := ui.Rect{
			X: baseX + (bottomNavTabW-w)/2,
			Y: baseY + (bottomNavTabH-h)/2,
			W: w,
			H: h,
		}
		p.Fill(pill, p.Theme().Resolve(theme.C.NavPillBg), h/2)
	})

	bar.Children(func() {
		for i, it := range items {
			idx := i
			item := it
			isActive := func() bool {
				return selectedIndex != nil && selectedIndex() == idx
			}
			initActive := float32(0)
			if ui.Untrack(isActive) {
				initActive = 1
			}
			prog := ui.NewAnimated(initActive, motion.SpringMicro)
			scaleAnim := ui.NewAnimated(1.0+0.05*initActive, motion.SpringMicro)

			lineSVG := icons.Line(item.Icon)
			duoSVG := icons.Duotone(item.Icon)

			var iconBox ui.Element
			btn := ui.Box().
				Role(ui.RoleButton).
				Focusable().
				Label(item.Label).
				Tooltip(item.Label).
				OnClick(item.OnClick).
				Style(
					s.Width(bottomNavTabW),
					s.Height(bottomNavTabH),
					s.Radius(bottomNavTabH/2),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
				)

			btn.Children(func() {
				iconBox = ui.Box().
					Ref(&iconBox).
					Style(
						s.Size(bottomNavIconS),
						ui.LivePose(ui.AnimatedPose{Scale: scaleAnim}),
					).
					Draw(func(p *ui.Painter, r ui.Rect) {
						t := clamp01(prog.Peek())
						if !prog.Settled() {
							p.AnimationFrame()
						}
						inactiveCol := p.Theme().Resolve(theme.C.NavInactiveIcon)
						activeCol := p.Theme().Resolve(theme.C.NavActiveIcon)
						fg := inactiveCol.Mix(activeCol, t)
						if 1-t > 0.01 {
							p.Icon(lineSVG, r, fg.Alpha(1-t))
						}
						if t > 0.01 {
							p.Icon(duoSVG, r, fg.Alpha(t))
						}
					})
			})

			if selectedIndex != nil {
				first := true
				ui.Watch(isActive, func(active, prev bool) {
					if first {
						first = false
						return
					}
					if active == prev {
						return
					}
					if active {
						prog.Set(1)
						scaleAnim.Set(1.05)
					} else {
						prog.Set(0)
						scaleAnim.Set(1.0)
					}
					iconBox.Repaint()
				})
			}
		}
	})

	return bar
}
