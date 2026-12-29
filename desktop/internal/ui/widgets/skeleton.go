package widgets

import (
	"math"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	DefaultSkeletonDelay   = 300 * time.Millisecond
	DefaultSkeletonMinShow = 500 * time.Millisecond
)

// DelayedFlag implements the No.017 anti-flicker loading gate:
// returns true only after source stays true for showDelay (>=300ms default),
// and once shown stays true for at least minShow (>=500ms default).
func DelayedFlag(source func() bool, showDelay, minShow time.Duration) ui.Reader[bool] {
	if showDelay <= 0 {
		showDelay = DefaultSkeletonDelay
	}
	if minShow <= 0 {
		minShow = DefaultSkeletonMinShow
	}
	c := ui.Current()
	shown := ui.NewSignal(false)
	var shownAt time.Time
	var cancelShow func()
	var cancelHide func()

	ui.Watch(source, func(loading, _ bool) {
		if loading {
			if cancelHide != nil {
				cancelHide()
				cancelHide = nil
			}
			if shown.Peek() || cancelShow != nil {
				return
			}
			cancelShow = c.After(showDelay, func() {
				cancelShow = nil
				if source() {
					shownAt = c.Now()
					shown.Set(true)
				}
			})
			return
		}

		// Loading ended.
		if cancelShow != nil {
			cancelShow()
			cancelShow = nil
		}
		if !shown.Peek() {
			return
		}
		elapsed := c.Now().Sub(shownAt)
		if elapsed >= minShow {
			shown.Set(false)
			return
		}
		if cancelHide != nil {
			cancelHide()
		}
		cancelHide = c.After(minShow-elapsed, func() {
			cancelHide = nil
			if !source() {
				shown.Set(false)
			}
		})
	})

	return shown
}

// SkeletonBar renders a calm loading bar (No.017). When ReduceMotion is off, a
// gentle highlight band sweeps every 1.2s; when reduced, it stays static.
func SkeletonBar(width s.Length, height, radius float32) ui.Element {
	return SkeletonBarWithMotion(width, height, radius, nil)
}

// SkeletonBarWithMotion is SkeletonBar with an optional loop-permission callback.
// Reuses a fixed-size [3]ui.GradientStop array for zero per-frame heap allocations.
func SkeletonBarWithMotion(width s.Length, height, radius float32, allowLoops func() bool) ui.Element {
	if height <= 0 {
		height = 12
	}
	if radius <= 0 {
		radius = 6
	}
	var stops [3]ui.GradientStop
	return ui.Box().
		Style(s.Width(width), s.Height(height), s.Radius(radius), s.Overflow(s.Clip)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			base := p.Theme().Resolve(theme.C.StackSurface1)
			shine := p.Theme().Resolve(theme.C.RimHighlight)
			p.Fill(r, base, radius)

			if p.ReduceMotion() || (allowLoops != nil && !allowLoops()) {
				return
			}
			// 1.2s linear sweep across the bar.
			sec := float64(p.Now().UnixNano()) / 1e9
			phase := float32(math.Mod(sec/1.2, 1.0))
			bandW := min(320, max(80, r.W*0.55))
			bx := r.X - bandW + (r.W+bandW)*phase
			stops[0] = ui.GradientStop{Color: s.Transparent, At: 0}
			stops[1] = ui.GradientStop{Color: shine, At: 0.5}
			stops[2] = ui.GradientStop{Color: s.Transparent, At: 1}
			p.Clip(r, radius, func() {
				p.FillGradient(ui.Rect{X: bx, Y: r.Y, W: bandW, H: r.H}, ui.LinearGradient{
					Angle: 90,
					Stops: stops[:],
				}, 0)
			})
			p.AnimationFrame()
		})
}

// SkeletonCard renders a calm multi-line card placeholder matching row heights.
func SkeletonCard(rows int) ui.Element {
	if rows <= 0 {
		rows = 3
	}
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(16),
		s.Gap(10),
		s.Radius(theme.RadiusLG),
		s.Background(theme.C.CardSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.C.CardStroke),
	).Children(func() {
		SkeletonBar(s.Percent(42), 14, 6)
		for i := 1; i < rows; i++ {
			w := s.Percent(92)
			if i == rows-1 {
				w = s.Percent(64)
			}
			SkeletonBar(w, 12, 6)
		}
	})
}
