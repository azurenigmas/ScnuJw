package widgets

import (
	"fmt"
	"math"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// AmbientCanvas paints the 3-point radial ambient glow over CanvasBg (1:1 Android
// AmbientBackground.kt) into a GPU-cached sibling backdrop layer so vertical
// scrolling blits one texture instead of re-evaluating 3 full-window radial
// gradients every frame.
func AmbientCanvas(children func()) ui.Element {
	root := ui.Box().
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Overflow(s.Clip),
		)

	root.Children(func() {
		ui.Box().
			IgnoreInput(true).
			AccessHidden(true).
			Style(
				s.Position(s.Absolute),
				s.Top(0),
				s.Left(0),
				s.Right(0),
				s.Bottom(0),
				s.Overflow(s.Clip),
			).
			Draw(func(p *ui.Painter, r ui.Rect) {
				pal := theme.Colors(p.Theme().Dark)
				p.Fill(r, pal.CanvasBg, 0)
				if r.W <= 0 || r.H <= 0 {
					return
				}
				scale := pal.AmbientGlowScale
				baseW := max(r.W, float32(420))
				p.Clip(r, 0, func() {
					for _, glow := range theme.AmbientGlows {
						tone := theme.ToneAt(glow.ToneIndex)
						rad := baseW * glow.RadiusScale
						cx := r.X + r.W*glow.CenterX
						cy := r.Y + r.H*glow.CenterY
						circleRect := ui.Rect{
							X: cx - rad,
							Y: cy - rad,
							W: rad * 2,
							H: rad * 2,
						}
						alpha := glow.AlphaWeight * scale
						stops := [2]ui.GradientStop{
							{Color: tone.Tint.Alpha(alpha), At: 0},
							{Color: tone.Tint.Alpha(0), At: 1},
						}
						p.FillRadialGradient(circleRect, ui.RadialGradient{
							Center: ui.Point{X: 0.5, Y: 0.5},
							Radius: rad,
							Stops:  stops[:],
						}, 0)
					}
				})
			}).
			Cache()

		if children != nil {
			ui.Box().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
			).Children(children)
		}
	})
	return root
}

func clamp01(v float32) float32 {
	if math.IsNaN(float64(v)) || v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

// CompletionRing renders an animated circular progress ring using SpringSpatial
// driven strictly via ui.Watch (never mutating animation state inside Draw).
func CompletionRing(progress func() float32, size, strokeW float32, accent s.Color) ui.Element {
	if size <= 0 {
		size = 44
	}
	if strokeW <= 0 {
		strokeW = 4.5
	}
	initVal := float32(0)
	if progress != nil {
		initVal = clamp01(ui.Untrack(progress))
	}
	pAnim := ui.NewAnimated(initVal, motion.SpringSpatial)

	var box ui.Element
	box = ui.Box().
		Ref(&box).
		Style(s.Size(size), s.Shrink(0)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			val := clamp01(pAnim.Peek())
			if !pAnim.Settled() {
				p.AnimationFrame()
			}
			cx := r.X + r.W/2
			cy := r.Y + r.H/2
			rad := min(r.W, r.H)/2 - strokeW/2
			if rad <= 0 {
				return
			}

			trackCol := p.Theme().Resolve(theme.C.StackSurface2)
			var track ui.Path
			track.Circle(cx, cy, rad)
			p.StrokePath(&track, strokeW, trackCol)

			if val <= 0.001 {
				return
			}

			accentCol := accent
			if accentCol == (s.Color{}) {
				accentCol = theme.C.Ink
			}
			resolvedAccent := p.Theme().Resolve(accentCol)

			var arc ui.Path
			arc.Cap(ui.RoundCap).Join(ui.RoundJoin)
			sweep := 2 * math.Pi * float64(val)
			if val >= 0.9995 {
				sweep = 2 * math.Pi
			}
			appendClockwiseArc(&arc, cx, cy, rad, -math.Pi/2, sweep)
			p.StrokePath(&arc, strokeW, resolvedAccent)
		})

	if progress != nil {
		first := true
		ui.Watch(progress, func(next, _ float32) {
			clamped := clamp01(next)
			if first {
				first = false
				return
			}
			pAnim.Set(clamped)
			box.Repaint()
		})
	}

	return box
}

// appendClockwiseArc appends a clockwise circular arc (screen coords: +Y down)
// from startAngle through sweep radians using up to 4 exact cubic Bezier segments.
func appendClockwiseArc(path *ui.Path, cx, cy, r float32, startAngle, sweep float64) {
	if sweep <= 0 || r <= 0 {
		return
	}
	if sweep > 2*math.Pi {
		sweep = 2 * math.Pi
	}
	segments := int(math.Ceil(sweep / (math.Pi / 2)))
	if segments < 1 {
		segments = 1
	}
	step := sweep / float64(segments)
	rf := float64(r)

	x0 := cx + float32(rf*math.Cos(startAngle))
	y0 := cy + float32(rf*math.Sin(startAngle))
	path.MoveTo(x0, y0)

	for i := 0; i < segments; i++ {
		a0 := startAngle + float64(i)*step
		a1 := a0 + step
		k := (4.0 / 3.0) * math.Tan(step/4.0) * rf

		sin0, cos0 := math.Sin(a0), math.Cos(a0)
		sin1, cos1 := math.Sin(a1), math.Cos(a1)

		sx := float64(cx) + rf*cos0
		sy := float64(cy) + rf*sin0
		ex := float64(cx) + rf*cos1
		ey := float64(cy) + rf*sin1

		c1x := sx - k*sin0
		c1y := sy + k*cos0
		c2x := ex + k*sin1
		c2y := ey - k*cos1

		path.CubeTo(float32(c1x), float32(c1y), float32(c2x), float32(c2y), float32(ex), float32(ey))
	}
}

// ScoreSparkBars renders up to 8 rounded vertical spark bars matching Android Hub's
// Grades card, normalizing scores via (score-50)/50 clamped to [0.18, 1.0].
func ScoreSparkBars(scores func() []float64, height float32) ui.Element {
	if height <= 0 {
		height = 28
	}
	var cached [8]float64
	count := 0

	var box ui.Element
	box = ui.Box().
		Ref(&box).
		Style(s.Width(s.Fill), s.Height(height)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if count <= 0 || r.W <= 0 || r.H <= 0 {
				return
			}
			const gap float32 = 4
			const rad float32 = 3

			ink := p.Theme().Resolve(theme.C.Ink)
			muted := ink.Alpha(0.28)

			// Highlight highest score (ties broken by latest bar).
			highlightIdx := count - 1
			best := cached[highlightIdx]
			for i := 0; i < count; i++ {
				if cached[i] >= best {
					best = cached[i]
					highlightIdx = i
				}
			}

			barW := (r.W - gap*float32(count-1)) / float32(count)
			if barW > 10 {
				barW = 10
			}
			if barW < 3 {
				barW = 3
			}

			for i := 0; i < count; i++ {
				norm := float32((cached[i] - 50.0) / 50.0)
				if norm < 0.18 {
					norm = 0.18
				}
				if norm > 1.0 {
					norm = 1.0
				}
				barH := max(rad*2, r.H*norm)
				if barH > r.H {
					barH = r.H
				}
				x := r.X + float32(i)*(barW+gap)
				y := r.Y + r.H - barH
				col := muted
				if i == highlightIdx {
					col = ink
				}
				p.Fill(ui.Rect{X: x, Y: y, W: barW, H: barH}, col, rad)
			}
		})

	if scores != nil {
		ui.Effect(func() {
			raw := scores()
			n := len(raw)
			if n > len(cached) {
				n = len(cached)
			}
			for i := 0; i < n; i++ {
				cached[i] = raw[i]
			}
			count = n
			box.Repaint()
		})
	}

	return box
}

// GlassCard renders a frosted glass bento tile matching Android's portrait card recipe
// (GlassRow fill, CardStroke 1px border, subtle top specular line, hover lift, tactile press).
func GlassCard(radius float32, extra s.Attr, onClick func(), children func()) ui.Element {
	if radius <= 0 {
		radius = theme.RadiusLG
	}
	base := s.Of(
		s.Direction(s.Vertical),
		s.Width(s.Fill),
		s.Padding(16),
		s.Gap(theme.GapItem),
		s.Radius(radius),
		s.Background(theme.C.GlassRow),
		s.BorderWidth(1),
		s.BorderColor(theme.C.CardStroke),
		s.Overflow(s.Clip),
	)

	el := ui.Column().Style(base)

	if onClick != nil {
		pressScale := ui.NewAnimated(1, motion.SpringPressFirm)
		el.Role(ui.RoleButton).
			Focusable().
			OnClick(onClick).
			OnPress(func(down bool) {
				if down {
					pressScale.Set(0.98)
				} else {
					pressScale.Set(1)
				}
			}).
			Style(
				s.Cursor(s.CursorPointer),
				s.Hover(
					s.Background(theme.C.CardSurface),
					s.BorderColor(theme.C.Hairline),
				),
				ui.Animate(motion.CardHover()),
				ui.LivePose(ui.AnimatedPose{Scale: pressScale}),
			)
	}

	el.Style(extra)

	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= radius*2 {
			return
		}
		rim := p.Theme().Resolve(theme.C.RimHighlight)
		alpha := float32(0.60)
		if p.Theme().Dark {
			alpha = 0.35
		}
		inset := min(radius*0.65, r.W*0.25)
		p.Line(r.X+inset, r.Y+1, r.X+r.W-inset, r.Y+1, 1, rim.Alpha(alpha))
	})

	if children != nil {
		el.Children(children)
	}
	return el
}

// SemesterStartSheetOptions configures SemesterStartSheet.
type SemesterStartSheetOptions struct {
	Open         *ui.Signal[bool]
	Term         func() domain.Term
	CurrentStart func() time.Time
	IsCustom     func() bool
	OnConfirm    func(time.Time)
	OnReset      func()
}

// SemesterStartSheet renders the 1:1 Android RootSemesterCalibratorOverlay as a
// bottom sheet in Portrait mode and a centered 360 DIP modal on Desktop.
func SemesterStartSheet(opts SemesterStartSheetOptions) {
	if opts.Open == nil {
		return
	}

	ui.DialogBase(opts.Open, func(backdrop, panel ui.Element) {
		c := ui.Current()
		winSize := c.Size()
		isPortrait := func() bool {
			w := winSize.Get().Width
			return w > 0 && w < theme.VerticalBreakpoint
		}

		var term domain.Term
		if opts.Term != nil {
			term = ui.Untrack(opts.Term)
		}
		defaultStart := jwxt.DefaultTermStart(term)
		initStart := defaultStart
		if opts.CurrentStart != nil {
			if cur := ui.Untrack(opts.CurrentStart); !cur.IsZero() {
				initStart = jwxt.MondayOf(cur)
			}
		}

		draft := ui.NewSignal(initStart)

		sameDay := func(a, b time.Time) bool {
			return a.Year() == b.Year() && a.Month() == b.Month() && a.Day() == b.Day()
		}
		isDefault := func() bool {
			return sameDay(draft.Get(), defaultStart)
		}
		isModified := func() bool {
			if !isDefault() {
				return true
			}
			return opts.IsCustom != nil && opts.IsCustom()
		}

		backdrop.Style(
			s.Background(theme.C.PanelDim),
			s.Dynamic(func() s.Attr {
				if isPortrait() {
					return s.Of(s.Justify(s.End), s.Align(s.Stretch), s.Padding(0))
				}
				return s.Of(s.Justify(s.Center), s.Align(s.Center), s.Padding(20))
			}),
		)

		panel.Label("开学日期设置").Style(
			s.Direction(s.Vertical),
			s.Gap(14),
			s.Background(theme.C.CardSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.C.CardStroke),
			s.Shadow(s.BoxShadow{
				Y:     16,
				Blur:  40,
				Color: s.LightDark(s.RGBA(15, 23, 42, 0.16), s.RGBA(0, 0, 0, 0.48)),
			}),
			s.Dynamic(func() s.Attr {
				if isPortrait() {
					return s.Of(
						s.Width(s.Fill),
						s.Radius(28, 28, 0, 0),
						s.Padding(12, 20, 24, 20),
					)
				}
				return s.Of(
					s.Width(360),
					s.MaxWidth(s.Percent(92)),
					s.Radius(theme.RadiusXL),
					s.Padding(20),
				)
			}),
			ui.Animate(motion.ModalEnter()),
			s.Enter(s.Opacity(0), s.Y(20)),
			s.Exit(s.Opacity(0), s.Y(14)),
		)

		// Portrait bottom-sheet grab handle.
		ui.Show(isPortrait, func() {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center)).Children(func() {
				ui.Box().Style(
					s.Width(36),
					s.Height(4),
					s.Radius(2),
					s.Background(theme.C.StackSurface2),
				)
			})
		})

		// Title + status badge + close button.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text("开学日期").Style(
				s.FontSize(17),
				s.FontWeight(s.Semibold),
				s.TextColor(theme.C.TextPrimary),
			)
			ui.Dynamic(func() {
				if !isDefault() || (opts.IsCustom != nil && opts.IsCustom()) {
					StatusBadge("已手动调整", "", BadgeInk)
				} else {
					StatusBadge("默认周一", "", BadgeNeutral)
				}
			})
			ui.Box().Style(s.Grow(1))
			IconButton("x", "关闭", func() {
				opts.Open.Set(false)
			})
		})

		// Subtitle & term label.
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Text("第 1 周固定从周一算起，左右按周调整").Style(
				s.FontSize(12.5),
				s.TextColor(theme.C.TextSecondary),
			)
			if term.XNM != "" {
				ui.Text(jwxt.TermFullLabel(term)).Style(
					s.FontSize(11.5),
					s.TextColor(theme.C.TextTertiary),
					theme.Tabular(),
				)
			}
		})

		// Stepper card: [ < | YYYY年M月D日 周一 + live preview | > ].
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(10),
			s.Padding(14, 12),
			s.Radius(theme.RadiusLG),
			s.Background(theme.C.StackSurface1),
			s.BorderWidth(1),
			s.BorderColor(theme.C.HairlineSoft),
		).Children(func() {
			stepBtn := func(iconName, tip string, deltaDays int) {
				ui.Box().
					Role(ui.RoleButton).
					Focusable().
					Label(tip).
					Tooltip(tip).
					OnClick(func() {
						draft.Set(jwxt.MondayOf(draft.Peek().AddDate(0, 0, deltaDays)))
					}).
					Style(
						s.Size(36),
						s.Shrink(0),
						s.Radius(18),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Background(theme.C.CardSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.C.CardStroke),
						s.TextColor(theme.C.TextPrimary),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.C.GlassControl)),
						s.Pressed(s.Scale(0.94)),
						ui.Animate(motion.ButtonTransition()),
					).Children(func() {
					ui.Icon(icons.Line(iconName)).Style(s.Size(16))
				})
			}

			stepBtn("chevron-left", "提前一周", -7)

			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(func() string {
						d := draft.Get()
						return fmt.Sprintf("%d年%d月%d日", d.Year(), int(d.Month()), d.Day())
					}).Style(
						s.FontSize(17),
						s.FontWeight(s.Semibold),
						s.TextColor(theme.C.TextPrimary),
						theme.Tabular(),
						s.NoWrap(true),
					)
					StatusBadge("周一", "", BadgeNeutral)
				})

				ui.Text(func() string {
					d := draft.Get()
					today := c.Now()
					if days := jwxt.DaysUntilStart(d, today); days > 0 {
						return fmt.Sprintf("距开学还有 %d 天", days)
					}
					return fmt.Sprintf("按此计算，本周为第 %d 周", jwxt.WeekOf(d, today))
				}).Style(
					s.FontSize(12),
					s.TextColor(theme.C.TextSecondary),
					theme.Tabular(),
					s.NoWrap(true),
				)
			})

			stepBtn("chevron-right", "推后一周", 7)
		})

		// Bottom action row: 恢复默认 + 完成.
		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
			Button("恢复默认", ButtonOptions{
				Variant:  VariantSecondary,
				Size:     SizeMD,
				Disabled: func() bool { return !isModified() },
			}, func() {
				draft.Set(defaultStart)
				if opts.OnReset != nil {
					opts.OnReset()
				}
				opts.Open.Set(false)
			})

			Button("完成", ButtonOptions{
				Variant:   VariantPrimary,
				Size:      SizeMD,
				FullWidth: true,
			}, func() {
				chosen := draft.Peek()
				if opts.OnConfirm != nil {
					opts.OnConfirm(chosen)
				}
				opts.Open.Set(false)
			}).Style(s.Grow(1))
		})
	})
}
