package widgets

import (
	"math"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// AgentState encodes the No.031 five-state rose loader (+ Idle).
type AgentState uint8

const (
	AgentIdle AgentState = iota
	AgentThinking // 3-petal rose, medium calm pace, no rotation
	AgentWorking  // 5-petal rose, accelerated rotation
	AgentWaiting  // 4-petal rose, slowed, softer track
	AgentDone     // 240ms fade-out then 420ms stroke check
	AgentError    // stroke X + single damped horizontal shake
)

// Label returns the accessible status announcement for the state.
func (st AgentState) Label() string {
	switch st {
	case AgentThinking:
		return "准备中"
	case AgentWorking:
		return "执行中"
	case AgentWaiting:
		return "等待确认"
	case AgentDone:
		return "已就绪"
	case AgentError:
		return "出错"
	default:
		return "空闲"
	}
}

const (
	roseSamples = 240
	roseTailLen = roseSamples * 22 / 100
)

// RoseLoader renders the No.031 ink-only mathematical rose curve (r = cos(k*theta))
// state indicator. When ReduceMotion is enabled or allowLoops returns false, it
// renders crisp static geometry and never schedules animation frames.
func RoseLoader(state *ui.Signal[AgentState], size float32, label string) ui.Element {
	return RoseLoaderWithMotion(state, size, label, nil)
}

// RoseLoaderWithMotion is RoseLoader with an optional predicate controlling
// whether continuous animation loops may run (e.g. tied to domain.MotionMode).
func RoseLoaderWithMotion(state *ui.Signal[AgentState], size float32, label string, allowLoops func() bool) ui.Element {
	if size <= 0 {
		size = 20
	}
	var lastState AgentState
	var stateChangedAt time.Time
	var prevK float64 = 3
	var currentK float64 = 3
	var initialized bool
	// Fixed-size buffers reused across frames (zero per-frame heap allocations).
	var ptsBuf [roseSamples + 1][2]float32
	var headBuf [roseTailLen + 1][2]float32

	var box ui.Element
	box = ui.Box().
		Ref(&box).
		Role(ui.RoleStatus).
		Label(func() string {
			if label != "" {
				return label
			}
			return state.Get().Label()
		}).
		Style(s.Size(size), s.Shrink(0)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			st := state.Peek()
			now := p.Now()
			reduced := p.ReduceMotion() || (allowLoops != nil && !allowLoops())

			if !initialized {
				initialized = true
				lastState = st
				stateChangedAt = now
				currentK = targetK(st)
				prevK = currentK
			} else if st != lastState {
				prevK = currentK
				lastState = st
				stateChangedAt = now
			}

			elapsed := now.Sub(stateChangedAt).Seconds()
			if elapsed < 0 {
				elapsed = 0
			}

			ink := p.Theme().Resolve(theme.C.Ink)
			strokeW := max(1.25, size*0.08)
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			rad := min(r.W, r.H) * 0.42

			switch st {
			case AgentIdle:
				p.Fill(ui.Rect{X: cx - rad*0.28, Y: cy - rad*0.28, W: rad * 0.56, H: rad * 0.56}, ink.Alpha(0.28), rad*0.28)
				return

			case AgentDone:
				if reduced {
					drawCheck(p, cx, cy, rad*0.9, strokeW, ink, 1)
					return
				}
				// 240ms fade-out then 420ms stroke check (No.031).
				const fadeDur = 0.24
				const drawDur = 0.42
				if elapsed < fadeDur {
					fade := float32(1 - elapsed/fadeDur)
					drawRose(p, &ptsBuf, &headBuf, cx, cy, rad, currentK, 0, strokeW, ink.Alpha(0.18*fade), ink.Alpha(fade), float32(elapsed))
					p.AnimationFrame()
					return
				}
				prog := float32(min(1, (elapsed-fadeDur)/drawDur))
				drawCheck(p, cx, cy, rad*0.9, strokeW, ink, prog)
				if prog < 1 {
					p.AnimationFrame()
				}
				return

			case AgentError:
				if reduced {
					drawCross(p, cx, cy, rad*0.8, strokeW, ink, 1)
					return
				}
				const drawDur = 0.28
				const shakeDur = 0.36
				prog := float32(min(1, elapsed/drawDur))
				shake := float32(0)
				if elapsed > 0 && elapsed < drawDur+shakeDur {
					t := (elapsed - drawDur*0.3) / shakeDur
					if t > 0 && t < 1 {
						shake = float32(math.Sin(t*math.Pi*4) * math.Exp(-5*t) * float64(size) * 0.14)
					}
				}
				drawCross(p, cx+shake, cy, rad*0.8, strokeW, ink, prog)
				if elapsed < drawDur+shakeDur {
					p.AnimationFrame()
				}
				return
			}

			// Active rose states: Thinking (k=3), Waiting (k=4), Working (k=5).
			target := targetK(st)
			if reduced {
				currentK = target
				trackAlpha := float32(0.20)
				if st == AgentWaiting {
					trackAlpha = 0.12
				}
				drawRose(p, &ptsBuf, &headBuf, cx, cy, rad, currentK, 0, strokeW, ink.Alpha(trackAlpha), ink, 0.15)
				return
			}

			// 520ms ease-out morph between petal counts.
			const morphDur = 0.52
			mt := min(1, elapsed/morphDur)
			eased := 1 - math.Pow(1-mt, 3)
			currentK = prevK + (target-prevK)*eased

			rot := 0.0
			speed := 0.55
			trackAlpha := float32(0.18)
			switch st {
			case AgentThinking:
				rot = 0
				speed = 0.45
			case AgentWorking:
				rot = elapsed * 1.45
				speed = 1.05
			case AgentWaiting:
				rot = 0
				speed = 0.24
				trackAlpha = 0.10
			}

			drawRose(p, &ptsBuf, &headBuf, cx, cy, rad, currentK, rot, strokeW, ink.Alpha(trackAlpha), ink, float32(math.Mod(elapsed*speed, 1.0)))
			p.AnimationFrame()
		})

	ui.Watch(state.Get, func(_, _ AgentState) {
		box.Repaint()
	})

	return box
}

func targetK(st AgentState) float64 {
	switch st {
	case AgentWorking:
		return 5
	case AgentWaiting:
		return 4
	default:
		return 3
	}
}

func drawRose(
	p *ui.Painter,
	pts *[roseSamples + 1][2]float32,
	head *[roseTailLen + 1][2]float32,
	cx, cy, rad float32,
	k, rot float64,
	strokeW float32,
	trackColor, headColor s.Color,
	headPhase float32,
) {
	// For odd integer k the rose closes over pi; for even/non-integer use 2*pi.
	period := 2 * math.Pi
	if math.Abs(k-math.Round(k)) < 0.01 && int(math.Round(k))%2 == 1 {
		period = math.Pi
	}

	for i := 0; i <= roseSamples; i++ {
		theta := period * float64(i) / roseSamples
		rv := float64(rad) * math.Cos(k*theta)
		ang := theta + rot
		pts[i] = [2]float32{
			cx + float32(rv*math.Cos(ang)),
			cy + float32(rv*math.Sin(ang)),
		}
	}
	p.StrokePolyline(pts[:], strokeW, trackColor)

	// Ink comet head (~22% of contour).
	start := int(headPhase * roseSamples)
	if start < 0 {
		start = 0
	}
	for i := 0; i <= roseTailLen; i++ {
		idx := (start + i) % roseSamples
		head[i] = pts[idx]
	}
	p.StrokePolyline(head[:], strokeW*1.15, headColor)
}

func drawCheck(p *ui.Painter, cx, cy, rad, strokeW float32, color s.Color, progress float32) {
	if progress <= 0 {
		return
	}
	var path ui.Path
	path.Cap(ui.RoundCap).Join(ui.RoundJoin)
	path.MoveTo(cx-rad*0.72, cy+rad*0.02).
		LineTo(cx-rad*0.18, cy+rad*0.58).
		LineTo(cx+rad*0.78, cy-rad*0.52)
	if progress < 1 {
		path.Trim(0, progress)
	}
	p.StrokePath(&path, strokeW*1.2, color)
}

func drawCross(p *ui.Painter, cx, cy, rad, strokeW float32, color s.Color, progress float32) {
	if progress <= 0 {
		return
	}
	p1 := min(1, progress*2)
	p2 := max(0, min(1, (progress-0.5)*2))
	var path1 ui.Path
	path1.Cap(ui.RoundCap)
	path1.MoveTo(cx-rad*0.65, cy-rad*0.65).LineTo(cx+rad*0.65, cy+rad*0.65)
	if p1 < 1 {
		path1.Trim(0, p1)
	}
	p.StrokePath(&path1, strokeW*1.2, color)

	if p2 > 0 {
		var path2 ui.Path
		path2.Cap(ui.RoundCap)
		path2.MoveTo(cx+rad*0.65, cy-rad*0.65).LineTo(cx-rad*0.65, cy+rad*0.65)
		if p2 < 1 {
			path2.Trim(0, p2)
		}
		p.StrokePath(&path2, strokeW*1.2, color)
	}
}
