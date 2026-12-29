package motion

import (
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/egoist/mygo/ui"
)

func TestPhysicalSpringsNoPanic(t *testing.T) {
	springs := []struct {
		name string
		anim ui.Animation
	}{
		{"SpringLiquidPill", SpringLiquidPill},
		{"SpringMicro", SpringMicro},
		{"SpringSpatial", SpringSpatial},
		{"SpringSegment", SpringSegment},
		{"SpringRail", SpringRail},
		{"SpringJelly", SpringJelly},
		{"SpringPressFirm", SpringPressFirm},
		{"SpringSidebarHover", SpringSidebarHover},
		{"SpringSnappy", SpringSnappy},
	}

	if SpringSnappy.Spring != SpringSegment.Spring {
		t.Fatalf("SpringSnappy.Spring must equal SpringSegment.Spring")
	}

	for _, tc := range springs {
		t.Run(tc.name, func(t *testing.T) {
			if tc.anim.Duration != 0 {
				t.Fatalf("%s has non-zero Animation.Duration = %v", tc.name, tc.anim.Duration)
			}
			sp := tc.anim.Spring
			if sp.Duration != 0 || sp.Bounce != 0 {
				t.Fatalf("%s mixes physical and perceptual spring fields: %+v", tc.name, sp)
			}
			if sp.Mass <= 0 || sp.Stiffness <= 0 || sp.Damping <= 0 {
				t.Fatalf("%s missing physical spring params: %+v", tc.name, sp)
			}
			if settle := sp.SettleTime(); settle <= 0 {
				t.Fatalf("%s SettleTime() = %v, want > 0", tc.name, settle)
			}
			if prog := sp.Progress(50 * time.Millisecond); prog <= 0 {
				t.Fatalf("%s Progress(50ms) = %v, want > 0", tc.name, prog)
			}
		})
	}

	// Verify instantiating ui.NewAnimated with every spring inside a live ui.Context never panics.
	tt := ui.NewTester(func() {
		for _, tc := range springs {
			a := ui.NewAnimated(0, tc.anim)
			a.Set(1)
			_ = a.Get()
		}
		sm := ui.NewAnimated(0, SpringSmooth)
		sm.Set(1)
		_ = sm.Get()
		ui.Text("springs-ok")
	}, 160, 80)
	t.Cleanup(tt.Close)
	tt.Frame()
	if !tt.HasText("springs-ok") {
		t.Fatal("expected view with physical springs to render")
	}
}

func TestDurationTokens(t *testing.T) {
	if DurXS != 120*time.Millisecond || DurSM != 180*time.Millisecond ||
		DurMD != 280*time.Millisecond || DurLG != 420*time.Millisecond {
		t.Fatalf("unexpected duration tokens: XS=%v SM=%v MD=%v LG=%v", DurXS, DurSM, DurMD, DurLG)
	}
}

func TestTransitions(t *testing.T) {
	if tr := CardHover(); !tr.Colors || !tr.Shadow || !tr.Pose {
		t.Fatalf("CardHover flags mismatch: %+v", tr)
	}
	if tr := PillSlide(); tr.Animation.Duration != DurPill {
		t.Fatalf("PillSlide duration = %v, want %v", tr.Animation.Duration, DurPill)
	}
	if tr := TabSlide(); tr.Animation.Duration != DurTab {
		t.Fatalf("TabSlide duration = %v, want %v", tr.Animation.Duration, DurTab)
	}
	if tr := ModalEnter(); tr.Animation.Duration != DurMD || tr.ExitDuration != 200*time.Millisecond {
		t.Fatalf("ModalEnter mismatch: %+v", tr)
	}
	if tr := DrawerSlide(); tr.Animation.Duration != DurDrawer {
		t.Fatalf("DrawerSlide mismatch: %+v", tr)
	}
	if tr := RowReorder(); !tr.Position {
		t.Fatalf("RowReorder must animate Position")
	}
	type k int
	if tr := MatchFlight(k(7)); tr.Match != k(7) || !tr.Fly || !tr.ScaleContent {
		t.Fatalf("MatchFlight mismatch: %+v", tr)
	}
}

func TestCustomLoopsAllowed(t *testing.T) {
	cases := []struct {
		mode   domain.MotionMode
		sysRed bool
		want   bool
	}{
		{domain.MotionSystem, false, true},
		{domain.MotionSystem, true, false},
		{domain.MotionFull, false, true},
		{domain.MotionFull, true, true},
		{domain.MotionReduced, false, false},
		{domain.MotionReduced, true, false},
		{domain.MotionOff, false, false},
		{domain.MotionOff, true, false},
	}
	for _, tc := range cases {
		if got := CustomLoopsAllowed(tc.mode, tc.sysRed); got != tc.want {
			t.Errorf("CustomLoopsAllowed(%q, %v) = %v, want %v", tc.mode, tc.sysRed, got, tc.want)
		}
	}
}

func TestApplyMotion(t *testing.T) {
	mode := ui.NewSignal(domain.MotionSystem)
	var gotReduced bool
	tt := ui.NewTester(func() {
		c := ui.Current()
		ui.Effect(func() {
			ApplyMotion(c, mode.Get())
			gotReduced = c.Preferences().ReduceMotion
		})
		ui.Text("ok")
	}, 160, 80)
	t.Cleanup(tt.Close)

	mode.Set(domain.MotionReduced)
	tt.Frame()
	if !gotReduced {
		t.Fatal("MotionReduced must set ReduceMotion=true")
	}
	mode.Set(domain.MotionFull)
	tt.Frame()
	if gotReduced {
		t.Fatal("MotionFull must set ReduceMotion=false")
	}
}
