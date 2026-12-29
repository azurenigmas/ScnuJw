package widgets

import (
	"fmt"

	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// IconTabItem configures a segment or tab entry (No.020).
type IconTabItem struct {
	ID         string
	Icon       string // Kubai line icon name
	Label      string // accessible label & optional visible caption
	Tooltip    string // defaults to Label when empty
	ShowLabel  bool   // show short text beside icon (false = icon-only minimal mode)
	BadgeDot   func() bool
	BadgeCount func() int
	Disabled   bool
}

// slidingTrack animates an indicator rect across measured sibling bounds.
// All animation state transitions (Jump/Set) happen strictly inside ui.Watch,
// NEVER inside Draw(). Draw() only reads anim.Get() and interpolates.
type slidingTrack struct {
	init      bool
	fromRect  ui.Rect // relative to group origin
	curRect   ui.Rect // relative to group origin
	targetIdx int
	anim      *ui.Animated
}

func newSlidingTrack(selectedIdx func() int, a ui.Animation, onChange func()) *slidingTrack {
	initIdx := -1
	if selectedIdx != nil {
		initIdx = ui.Untrack(selectedIdx)
	}
	st := &slidingTrack{
		targetIdx: initIdx,
		anim:      ui.NewAnimated(1, a),
	}
	if selectedIdx != nil {
		first := true
		ui.Watch(selectedIdx, func(next, prev int) {
			if first {
				first = false
				st.targetIdx = next
				return
			}
			if next == prev {
				return
			}
			st.targetIdx = next
			if st.init && next >= 0 {
				st.fromRect = st.curRect
				st.anim.Stop()
				st.anim.Jump(0)
				st.anim.Set(1)
			}
			if onChange != nil {
				onChange()
			}
		})
	}
	return st
}

// resetSnap makes the next resolve snap without sliding (used when a faded-out
// hover pill re-enters at a new item). Must be called from Watch/event handlers,
// never from Draw().
func (st *slidingTrack) resetSnap() {
	st.init = false
}

// resolve interpolates the indicator rect in group coordinates. Pure read of
// anim.Peek() — zero Jump/Set calls inside Draw(). Requests p.AnimationFrame()
// on every vsync frame until the spring settles so the capsule never freezes
// mid-slide.
func (st *slidingTrack) resolve(p *ui.Painter, groupRect, itemRect ui.Rect) (ui.Rect, bool) {
	if itemRect.W <= 0 || itemRect.H <= 0 {
		return ui.Rect{}, false
	}
	rel := ui.Rect{
		X: itemRect.X - groupRect.X,
		Y: itemRect.Y - groupRect.Y,
		W: itemRect.W,
		H: itemRect.H,
	}
	if !st.init {
		st.init = true
		st.fromRect = rel
		st.curRect = rel
		return ui.Rect{
			X: groupRect.X + rel.X,
			Y: groupRect.Y + rel.Y,
			W: rel.W,
			H: rel.H,
		}, true
	}

	t := st.anim.Peek()
	if !st.anim.Settled() {
		p.AnimationFrame()
	}
	st.curRect = ui.Rect{
		X: st.fromRect.X + (rel.X-st.fromRect.X)*t,
		Y: st.fromRect.Y + (rel.Y-st.fromRect.Y)*t,
		W: st.fromRect.W + (rel.W-st.fromRect.W)*t,
		H: st.fromRect.H + (rel.H-st.fromRect.H)*t,
	}

	return ui.Rect{
		X: groupRect.X + st.curRect.X,
		Y: groupRect.Y + st.curRect.Y,
		W: st.curRect.W,
		H: st.curRect.H,
	}, true
}

// IconSegmented renders an intrinsic-width segmented control built on ui.SegmentedBase.
// The single sliding pill is painted in seg.Group.Draw — guaranteed to sit strictly
// underneath every segment's icon and label at every animation frame.
func IconSegmented(selected *ui.Signal[int], label string, items []IconTabItem) *ui.SegmentedParts {
	seg := ui.SegmentedBase(selected)
	segEls := make([]ui.Element, 0, len(items))
	tracker := newSlidingTrack(selected.Get, motion.SpringSegment, func() {
		seg.Group.Repaint()
	})

	seg.Group.Label(label).Style(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.AlignSelf(s.Start),
		s.Shrink(0),
		s.Padding(3),
		s.Gap(2),
		s.Radius(theme.RadiusMD),
		s.Background(theme.C.ControlTrack),
		s.BorderWidth(1),
		s.BorderColor(theme.C.HairlineSoft),
	)

	seg.Group.Draw(func(p *ui.Painter, r ui.Rect) {
		idx := tracker.targetIdx
		if idx < 0 || idx >= len(segEls) {
			return
		}
		gb := seg.Group.LayoutBounds()
		pillRect, ok := tracker.resolve(p, gb, segEls[idx].LayoutBounds())
		if !ok {
			return
		}
		drawRect := ui.Rect{
			X: r.X + (pillRect.X - gb.X),
			Y: r.Y + (pillRect.Y - gb.Y),
			W: pillRect.W,
			H: pillRect.H,
		}
		dark := p.Theme().Dark
		pillBG := p.Theme().Resolve(theme.C.CardSurface)
		shCol := s.RGBA(15, 23, 42, 0.08)
		if dark {
			pillBG = p.Theme().Resolve(theme.C.StackSurface2)
			shCol = s.RGBA(0, 0, 0, 0.35)
		}
		p.Shadow(drawRect, theme.RadiusSM, 0, 1, 3, 0, shCol)
		p.Fill(drawRect, pillBG, theme.RadiusSM)
	})

	seg.Group.Children(func() {
		for i, item := range items {
			idx := i
			it := item
			tip := it.Tooltip
			if tip == "" {
				tip = it.Label
			}
			el := seg.Segment().
				Label(it.Label).
				Tooltip(tip).
				Disabled(it.Disabled).
				Style(
					s.Direction(s.Horizontal),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Height(28),
					s.Padding(0, 10),
					s.Gap(6),
					s.Radius(theme.RadiusSM),
					s.Shrink(0),
					s.Cursor(s.CursorPointer),
					s.TextColor(theme.C.TextSecondary),
					s.Hover(s.TextColor(theme.C.TextPrimary)),
					s.Checked(s.TextColor(theme.C.TextPrimary)),
					s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)),
					ui.Animate(motion.CardHover()),
				)
			segEls = append(segEls, el)

			el.Children(func() {
				if it.Icon != "" {
					ui.Icon(icons.Line(it.Icon)).Style(s.Size(15), s.Shrink(0))
				}
				if it.ShowLabel && it.Label != "" {
					ui.Text(it.Label).Style(
						s.FontSize(12.5),
						s.FontWeight(s.Medium),
						s.NoWrap(true),
					)
				}
				if it.BadgeDot != nil {
					ui.Show(func() bool { return it.BadgeDot() && selected.Get() != idx }, func() {
						ui.Box().Style(
							s.Size(6),
							s.Radius(3),
							s.Shrink(0),
							s.Background(theme.C.UrgentAccent),
						)
					})
				}
			})
		}
	})

	return seg
}

// IconTabs renders an in-page icon tab strip built on ui.TabsBase with strictly centered icons,
// floating corner badges, and a single parent-drawn sliding bottom underline.
func IconTabs(selected *ui.Signal[int], label string, items []IconTabItem) *ui.TabsParts {
	tabs := ui.TabsBase(selected)
	tabEls := make([]ui.Element, 0, len(items))
	tracker := newSlidingTrack(selected.Get, motion.SpringSegment, func() {
		tabs.List.Repaint()
	})

	tabs.List.Label(label).Style(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.AlignSelf(s.Start),
		s.Shrink(0),
		s.Gap(4),
		s.BorderWidth(s.Pad(0, 0, 1, 0)),
		s.BorderColor(theme.C.Hairline),
		s.Padding(0, 2),
	)

	tabs.List.Draw(func(p *ui.Painter, r ui.Rect) {
		idx := tracker.targetIdx
		if idx < 0 || idx >= len(tabEls) {
			return
		}
		gb := tabs.List.LayoutBounds()
		barRect, ok := tracker.resolve(p, gb, tabEls[idx].LayoutBounds())
		if !ok {
			return
		}
		inset := float32(10)
		w := max(float32(12), barRect.W-inset*2)
		lineRect := ui.Rect{
			X: r.X + (barRect.X - gb.X) + inset,
			Y: r.Y + r.H - 2,
			W: w,
			H: 2,
		}
		p.Fill(lineRect, p.Theme().Resolve(theme.C.Ink), 1)
	})

	tabs.List.Children(func() {
		for _, item := range items {
			it := item
			tip := it.Tooltip
			if tip == "" {
				tip = it.Label
			}
			padX := float32(14)
			minW := float32(44)
			if it.ShowLabel && it.Label != "" {
				padX = 12
				minW = 0
			}
			el := tabs.Tab().
				Label(it.Label).
				Tooltip(tip).
				Disabled(it.Disabled).
				Style(
					s.Direction(s.Horizontal),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Gap(6),
					s.MinWidth(minW),
					s.Height(36),
					s.Padding(0, padX),
					s.Shrink(0),
					s.Cursor(s.CursorPointer),
					s.TextColor(theme.C.TextSecondary),
					s.Hover(s.TextColor(theme.C.TextPrimary)),
					s.Checked(s.TextColor(theme.C.TextPrimary)),
					s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)),
					ui.Animate(motion.CardHover()),
				)
			tabEls = append(tabEls, el)

			el.Children(func() {
				ui.Icon(icons.Line(it.Icon)).Style(s.Size(16), s.Shrink(0))
				if it.ShowLabel && it.Label != "" {
					ui.Text(it.Label).Style(
						s.FontSize(13),
						s.FontWeight(s.Medium),
						s.NoWrap(true),
					)
				}

				if it.BadgeCount != nil {
					ui.Show(func() bool { return it.BadgeCount() > 0 }, func() {
						ui.Box().
							IgnoreInput(true).
							Style(
								s.Position(s.Absolute),
								s.Top(3),
								s.Right(3),
								s.MinWidth(15),
								s.Height(15),
								s.Padding(0, 4),
								s.Radius(8),
								s.Background(theme.C.UrgentAccent),
								s.Align(s.Center),
								s.Justify(s.Center),
							).Children(func() {
							ui.Text(func() string {
								c := it.BadgeCount()
								if c <= 0 {
									return ""
								}
								if c > 99 {
									return "99+"
								}
								return fmt.Sprintf("%d", c)
							}).Style(s.FontSize(9.5), s.FontWeight(s.Semibold), s.TextColor(s.RGB(255, 255, 255)), theme.Tabular())
						})
					})
				} else if it.BadgeDot != nil {
					ui.Show(it.BadgeDot, func() {
						ui.Box().
							IgnoreInput(true).
							Style(
								s.Position(s.Absolute),
								s.Top(7),
								s.Right(8),
								s.Size(6),
								s.Radius(3),
								s.Background(theme.C.UrgentAccent),
							)
					})
				}
			})
		}
	})

	return tabs
}
