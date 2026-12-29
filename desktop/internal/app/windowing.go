package app

import (
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/egoist/mygo"
)

const (
	standardDefaultW = 980
	standardDefaultH = 640
	verticalDefaultW = 400
	verticalDefaultH = 720
	minWinW          = 380
	minWinH          = 460
	winWorkMargin    = 12
	boundsSaveDelay  = 500 * time.Millisecond
)

var fallbackWorkArea = mygo.Rectangle{X: 0, Y: 0, Width: 1280, Height: 720}

// activeDisplayWorkArea returns the usable work area of the display currently
// hosting win, falling back to the primary display and then a safe 1280x720 rect.
func activeDisplayWorkArea(win *mygo.Window) mygo.Rectangle {
	if win != nil {
		b := win.Bounds()
		if b.Width > 0 && b.Height > 0 {
			disp := mygo.Screen.DisplayMatching(b)
			if disp.WorkArea.Width > 0 && disp.WorkArea.Height > 0 {
				return disp.WorkArea
			}
		}
	}
	primary := mygo.Screen.PrimaryDisplay()
	if primary.WorkArea.Width > 0 && primary.WorkArea.Height > 0 {
		return primary.WorkArea
	}
	return fallbackWorkArea
}

// effectiveMinHeight clamps the window minimum height so high-DPI displays
// (e.g. 1080p@200% with 500 DIP height) never force an oversized minimum window.
func effectiveMinHeight(wa mygo.Rectangle) int {
	if wa.Height <= 0 {
		return minWinH
	}
	capH := wa.Height - 40
	if capH < 360 {
		capH = 360
	}
	if capH < minWinH {
		return capH
	}
	return minWinH
}

// clampBoundsToWorkArea constrains b cleanly inside wa (respecting margin when space
// allows) and handles high-DPI displays such as 1080p@150% (672 DIP) and 200% (500 DIP).
func clampBoundsToWorkArea(b, wa mygo.Rectangle, margin int) mygo.Rectangle {
	if wa.Width <= 0 || wa.Height <= 0 {
		return b
	}
	if margin < 0 {
		margin = 0
	}

	availW := wa.Width - margin*2
	if availW < minWinW {
		availW = wa.Width
	}
	if availW < 1 {
		availW = 1
	}

	availH := wa.Height - margin*2
	if availH < minWinH {
		availH = wa.Height
	}
	if availH < 1 {
		availH = 1
	}

	w := b.Width
	if w < minWinW {
		w = minWinW
	}
	if w > availW {
		w = availW
	}

	h := b.Height
	if h < minWinH {
		h = minWinH
	}
	if h > availH {
		h = availH
	}

	effMarginX := margin
	if wa.Width-w < effMarginX*2 {
		effMarginX = (wa.Width - w) / 2
		if effMarginX < 0 {
			effMarginX = 0
		}
	}
	effMarginY := margin
	if wa.Height-h < effMarginY*2 {
		effMarginY = (wa.Height - h) / 2
		if effMarginY < 0 {
			effMarginY = 0
		}
	}

	minX := wa.X + effMarginX
	maxX := wa.X + wa.Width - w - effMarginX
	minY := wa.Y + effMarginY
	maxY := wa.Y + wa.Height - h - effMarginY

	x := b.X
	if x < minX {
		x = minX
	} else if x > maxX {
		x = maxX
	}

	y := b.Y
	if y < minY {
		y = minY
	} else if y > maxY {
		y = maxY
	}

	return mygo.Rectangle{X: x, Y: y, Width: w, Height: h}
}

func rectContainsPoint(r mygo.Rectangle, x, y int) bool {
	return r.Width > 0 && r.Height > 0 &&
		x >= r.X && x < r.X+r.Width &&
		y >= r.Y && y < r.Y+r.Height
}

func displayWorkAreaForPoint(displays []mygo.Display, x, y int) (mygo.Rectangle, bool) {
	for _, d := range displays {
		hitRect := d.Bounds
		if hitRect.Width <= 0 || hitRect.Height <= 0 {
			hitRect = d.WorkArea
		}
		if !rectContainsPoint(hitRect, x, y) {
			continue
		}
		if d.WorkArea.Width > 0 && d.WorkArea.Height > 0 {
			return d.WorkArea, true
		}
		if d.Bounds.Width > 0 && d.Bounds.Height > 0 {
			return d.Bounds, true
		}
	}
	return mygo.Rectangle{}, false
}

func defaultSizeForMode(mode domain.WindowMode) (int, int) {
	if mode == domain.WindowVertical {
		return verticalDefaultW, verticalDefaultH
	}
	return standardDefaultW, standardDefaultH
}

// computeModeBounds calculates the target window bounds for targetMode:
//   - If saved has valid dimensions, restores saved clamped to the connected display
//     containing its center (falling back to wa if that display is disconnected).
//   - Otherwise preserves curBounds center (or centers inside wa when curBounds is empty)
//     using the target mode's default dimensions, clamped cleanly inside wa.
func computeModeBounds(
	curBounds, wa mygo.Rectangle,
	displays []mygo.Display,
	targetMode domain.WindowMode,
	saved *domain.WindowBounds,
) mygo.Rectangle {
	if wa.Width <= 0 || wa.Height <= 0 {
		wa = fallbackWorkArea
	}

	if saved != nil && saved.Width >= minWinW && saved.Height >= minWinH {
		savedRect := mygo.Rectangle{
			X:      saved.X,
			Y:      saved.Y,
			Width:  saved.Width,
			Height: saved.Height,
		}
		cx := saved.X + saved.Width/2
		cy := saved.Y + saved.Height/2
		if dispWA, ok := displayWorkAreaForPoint(displays, cx, cy); ok {
			return clampBoundsToWorkArea(savedRect, dispWA, winWorkMargin)
		}
		return clampBoundsToWorkArea(savedRect, wa, winWorkMargin)
	}

	defW, defH := defaultSizeForMode(targetMode)
	cx := wa.X + wa.Width/2
	cy := wa.Y + wa.Height/2
	if curBounds.Width > 0 && curBounds.Height > 0 {
		cx = curBounds.X + curBounds.Width/2
		cy = curBounds.Y + curBounds.Height/2
	}
	raw := mygo.Rectangle{
		X:      cx - defW/2,
		Y:      cy - defH/2,
		Width:  defW,
		Height: defH,
	}
	return clampBoundsToWorkArea(raw, wa, winWorkMargin)
}

func rectToWindowBounds(r mygo.Rectangle) *domain.WindowBounds {
	if r.Width < minWinW || r.Height < minWinH {
		return nil
	}
	return &domain.WindowBounds{
		X:      r.X,
		Y:      r.Y,
		Width:  r.Width,
		Height: r.Height,
	}
}

func (a *App) savedBoundsForMode(cfg domain.Settings, mode domain.WindowMode) *domain.WindowBounds {
	if mode == domain.WindowVertical {
		return cfg.VerticalWinBounds
	}
	return cfg.StandardWinBounds
}

func (a *App) initialMainWindowBounds(cfg domain.Settings) (mygo.Rectangle, mygo.Rectangle) {
	wa := activeDisplayWorkArea(nil)
	displays := mygo.Screen.Displays()
	saved := a.savedBoundsForMode(cfg, cfg.WindowMode)
	bounds := computeModeBounds(mygo.Rectangle{}, wa, displays, cfg.WindowMode, saved)
	if dispWA, ok := displayWorkAreaForPoint(displays, bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); ok {
		wa = dispWA
	}
	return bounds, wa
}

// setWindowMode snapshots the current non-maximized bounds, updates settings,
// clamps minimum size for the target display, and applies a single atomic SetBounds.
func (a *App) setWindowMode(mode domain.WindowMode) {
	if mode != domain.WindowVertical {
		mode = domain.WindowStandard
	}
	prevCfg := a.state.Settings.Peek()
	prevMode := prevCfg.WindowMode
	if prevMode != domain.WindowVertical {
		prevMode = domain.WindowStandard
	}

	var curBounds mygo.Rectangle
	var snap *domain.WindowBounds
	wasMaximized := false
	if a.mainWin != nil {
		wasMaximized = a.mainWin.IsMaximized()
		curBounds = a.mainWin.Bounds()
		if !wasMaximized && !a.mainWin.IsMinimized() {
			snap = rectToWindowBounds(curBounds)
		}
	}

	wa := activeDisplayWorkArea(a.mainWin)
	displays := mygo.Screen.Displays()
	savedTarget := a.savedBoundsForMode(prevCfg, mode)
	if mode == prevMode && snap != nil {
		savedTarget = snap
	}
	target := computeModeBounds(curBounds, wa, displays, mode, savedTarget)

	targetWA := wa
	if dispWA, ok := displayWorkAreaForPoint(displays, target.X+target.Width/2, target.Y+target.Height/2); ok {
		targetWA = dispWA
	}

	a.updateSettings(func(cfg *domain.Settings) {
		if snap != nil {
			if prevMode == domain.WindowVertical {
				cfg.VerticalWinBounds = snap
			} else {
				cfg.StandardWinBounds = snap
			}
		}
		cfg.WindowMode = mode
	})

	if a.mainWin == nil {
		return
	}

	a.mainWin.SetMinimumSize(minWinW, effectiveMinHeight(targetWA))
	if wasMaximized {
		a.mainWin.Unmaximize()
	}
	a.mainWin.SetBounds(target)
}

func (a *App) toggleWindowMode() {
	if a.state.CompactVertical.Peek() || a.state.Settings.Peek().WindowMode == domain.WindowVertical {
		a.setWindowMode(domain.WindowStandard)
		return
	}
	a.setWindowMode(domain.WindowVertical)
}

func (a *App) scheduleBoundsPersist() {
	a.boundsSaveMu.Lock()
	defer a.boundsSaveMu.Unlock()
	if a.boundsSaveTimer != nil {
		a.boundsSaveTimer.Stop()
	}
	a.boundsSaveTimer = time.AfterFunc(boundsSaveDelay, func() {
		if a.quitting {
			return
		}
		a.runUI(func() {
			a.persistCurrentWindowBounds()
		})
	})
}

func (a *App) stopBoundsSaveTimer() {
	a.boundsSaveMu.Lock()
	if a.boundsSaveTimer != nil {
		a.boundsSaveTimer.Stop()
		a.boundsSaveTimer = nil
	}
	a.boundsSaveMu.Unlock()
}

func (a *App) persistCurrentWindowBounds() {
	if a.mainWin == nil || a.mainWin.IsDestroyed() || a.mainWin.IsMaximized() || a.mainWin.IsMinimized() {
		return
	}
	snap := rectToWindowBounds(a.mainWin.Bounds())
	if snap == nil {
		return
	}
	cfg := a.state.Settings.Peek()
	mode := cfg.WindowMode
	if mode != domain.WindowVertical {
		mode = domain.WindowStandard
	}
	prev := a.savedBoundsForMode(cfg, mode)
	if prev != nil && *prev == *snap {
		return
	}
	a.updateSettings(func(c *domain.Settings) {
		if mode == domain.WindowVertical {
			c.VerticalWinBounds = snap
		} else {
			c.StandardWinBounds = snap
		}
	})
}
