package motion

import (
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/egoist/mygo/ui"
)

// Easing curves specified by Vibe Design Tips No.011.
var (
	// EaseOut enters elements (toast, menu, popover, drawer).
	EaseOut = ui.CubicBezier(0, 0, 0.58, 1)
	// EaseOutStrong settles small clicked elements (icons, active pill).
	EaseOutStrong = ui.CubicBezier(0.22, 1, 0.36, 1)
	// EaseIn exits elements (toast timeout, overlay close, row removal).
	EaseIn = ui.CubicBezier(0.42, 0, 1, 1)
	// EaseInOut repositions elements in place (tab indicator, row shift).
	EaseInOut = ui.CubicBezier(0.42, 0, 0.58, 1)
	// EaseOvershoot confirms small controls (<= 64 DIP, low frequency).
	EaseOvershoot = ui.CubicBezier(0.34, 1.56, 0.64, 1)
)

// Physical spring system ported 1:1 from Android AppMotion.
// Every physical spring strictly uses Mass/Stiffness/Damping (never combined
// with Duration/Bounce, which panics in MyGo).
var (
	// SpringLiquidPill drives floating nav & sidebar active capsule (zeta=0.72, k=360).
	SpringLiquidPill = ui.Animation{Spring: ui.SpringOptions{Mass: 1, Stiffness: 360, Damping: 27.32, Precision: 0.0005}}
	// SpringMicro drives micro-interactions such as icon crossfades & micro-lifts (zeta=0.75, k=540).
	SpringMicro = ui.Animation{Spring: ui.SpringOptions{Mass: 1, Stiffness: 540, Damping: 34.86, Precision: 0.001}}
	// SpringSpatial drives page/sheet/ring spatial transitions without bounce (zeta=0.90, k=380).
	SpringSpatial = ui.Animation{Spring: ui.SpringOptions{Mass: 1, Stiffness: 380, Damping: 35.09, Precision: 0.0005}}
	// SpringSegment drives segmented controls and tab sliders (zeta=0.80, k=420).
	SpringSegment = ui.Animation{Spring: ui.SpringOptions{Mass: 1, Stiffness: 420, Damping: 32.79, Precision: 0.001}}
	// SpringRail drives timetable time-rail expand/collapse (zeta=0.92, k=360).
	SpringRail = ui.Animation{Spring: ui.SpringOptions{Mass: 1, Stiffness: 360, Damping: 34.91, Precision: 0.001}}
	// SpringJelly drives expressive spring rebound (zeta=0.52, k=420).
	SpringJelly = ui.Animation{Spring: ui.SpringOptions{Mass: 1, Stiffness: 420, Damping: 21.31, Precision: 0.001}}
	// SpringPressFirm drives crisp tactile press-down feedback (zeta=0.80, k=700).
	SpringPressFirm = ui.Animation{Spring: ui.SpringOptions{Mass: 1, Stiffness: 700, Damping: 42.33, Precision: 0.001}}
	// SpringSidebarHover drives Muse-style sidebar hover pill glide (zeta=0.78, k=460).
	SpringSidebarHover = ui.Animation{Spring: ui.SpringOptions{Mass: 1, Stiffness: 460, Damping: 33.46, Precision: 0.001}}

	// SpringSnappy aliases SpringSegment for consistent physical spring motion.
	SpringSnappy = SpringSegment
	SpringSmooth = ui.Smooth
)

// Duration tokens (Vibe Design Tips No.011 / No.016 / No.022 / No.036).
const (
	DurXS       = 120 * time.Millisecond
	DurSM       = 180 * time.Millisecond
	DurMD       = 280 * time.Millisecond
	DurLG       = 420 * time.Millisecond
	DurPill     = 260 * time.Millisecond
	DurTab      = 240 * time.Millisecond
	DurDrawer   = 320 * time.Millisecond
	DurEmptyIn  = 300 * time.Millisecond
	DurEmptyOut = 180 * time.Millisecond
	DurToastIn  = 500 * time.Millisecond
	DurToastOut = 220 * time.Millisecond
	DurBtnColor = 160 * time.Millisecond
	DurBtnMove  = 140 * time.Millisecond
)

// CardHover returns the standard card hover/press transition.
func CardHover() *ui.Transition {
	return &ui.Transition{
		Animation: ui.Animation{Duration: DurXS, Ease: EaseOut},
		Colors:    true,
		Shadow:    true,
		Pose:      true,
	}
}

// ButtonTransition returns the No.001 tactile button transition.
func ButtonTransition() *ui.Transition {
	return &ui.Transition{
		Animation: ui.Animation{Duration: DurBtnMove, Ease: EaseOut},
		Colors:    true,
		Shadow:    true,
		Pose:      true,
	}
}

// PillSlide returns the 260ms EaseOutStrong active pill transition (No.015 / No.036).
func PillSlide() *ui.Transition {
	return &ui.Transition{
		Animation: ui.Animation{Duration: DurPill, Ease: EaseOutStrong},
		Colors:    true,
		Opacity:   true,
		Pose:      true,
		Position:  true,
		Size:      true,
	}
}

// TabSlide returns the 240ms EaseInOut indicator slide transition.
func TabSlide() *ui.Transition {
	return &ui.Transition{
		Animation: ui.Animation{Duration: DurTab, Ease: EaseInOut},
		Colors:    true,
		Opacity:   true,
		Pose:      true,
		Position:  true,
		Size:      true,
	}
}

// ModalEnter returns the dialog enter/exit transition (280ms EaseOut / 200ms EaseIn).
func ModalEnter() *ui.Transition {
	return &ui.Transition{
		Animation:    ui.Animation{Duration: DurMD, Ease: EaseOut},
		Colors:       true,
		Opacity:      true,
		Shadow:       true,
		Pose:         true,
		ExitDuration: 200 * time.Millisecond,
		ExitEase:     EaseIn,
	}
}

// DrawerSlide returns the non-bouncing 320ms EaseOut drawer transition (No.027).
func DrawerSlide() *ui.Transition {
	return &ui.Transition{
		Animation:    ui.Animation{Duration: DurDrawer, Ease: EaseOut},
		Opacity:      true,
		Pose:         true,
		ExitDuration: 220 * time.Millisecond,
		ExitEase:     EaseIn,
	}
}

// RowReorder returns the snappy spring position glide for list insertions/removals (No.014).
func RowReorder() *ui.Transition {
	return &ui.Transition{
		Animation:    SpringSnappy,
		Opacity:      true,
		Pose:         true,
		Position:     true,
		ExitDuration: 200 * time.Millisecond,
		ExitEase:     EaseIn,
	}
}

// MatchFlight returns a shared-element flying transition (No.015).
func MatchFlight(key any) *ui.Transition {
	return &ui.Transition{
		Animation:    SpringSmooth,
		Colors:       true,
		Opacity:      true,
		Radius:       true,
		Shadow:       true,
		Match:        key,
		Fly:          true,
		ScaleContent: true,
	}
}

// EmptyTransition returns the No.022 empty-state enter (300ms EaseOut) and exit (180ms EaseIn).
func EmptyTransition() *ui.Transition {
	return &ui.Transition{
		Animation:    ui.Animation{Duration: DurEmptyIn, Ease: EaseOut},
		Opacity:      true,
		Pose:         true,
		ExitDuration: DurEmptyOut,
		ExitEase:     EaseIn,
	}
}

// SidebarTransition returns the smooth width/opacity transition for sidebar elements.
func SidebarTransition() *ui.Transition {
	return &ui.Transition{
		Animation: ui.Animation{Duration: DurPill, Ease: EaseOutStrong},
		Colors:    true,
		Opacity:   true,
		Width:     true,
	}
}

// ToastTransition returns the No.016 toast enter (500ms EaseOut) and exit (220ms EaseIn).
func ToastTransition() *ui.Transition {
	return &ui.Transition{
		Animation:    ui.Animation{Duration: DurToastIn, Ease: EaseOut},
		Opacity:      true,
		Pose:         true,
		ExitDuration: DurToastOut,
		ExitEase:     EaseIn,
	}
}

// ApplyMotion maps domain.MotionMode onto MyGo's window motion setting.
// MotionOff maps to ui.MotionReduced on the engine while CustomLoopsAllowed
// separately disables custom frame loops (rose loader, skeleton shimmer).
func ApplyMotion(ctx *ui.Context, mode domain.MotionMode) {
	switch mode {
	case domain.MotionFull:
		ctx.SetMotion(ui.MotionFull)
	case domain.MotionReduced, domain.MotionOff:
		ctx.SetMotion(ui.MotionReduced)
	default:
		ctx.SetMotion(ui.MotionSystem)
	}
}

// CustomLoopsAllowed reports whether continuous custom animation loops (e.g.
// No.031 rose loader, No.017 skeleton shimmer) may start under the active mode.
func CustomLoopsAllowed(mode domain.MotionMode, systemReduced bool) bool {
	switch mode {
	case domain.MotionFull:
		return true
	case domain.MotionReduced, domain.MotionOff:
		return false
	default:
		return !systemReduced
	}
}
