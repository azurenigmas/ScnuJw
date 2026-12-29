package theme

import (
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPalettesAndAndroidTokens(t *testing.T) {
	light := Colors(false)
	dark := Colors(true)
	if light.IsDark || !dark.IsDark {
		t.Fatalf("unexpected IsDark flags: light=%v dark=%v", light.IsDark, dark.IsDark)
	}
	if light.CanvasBg != s.Hex("#F6F7FA") || dark.CanvasBg != s.Hex("#0E1015") {
		t.Fatalf("CanvasBg mismatch: light=%v dark=%v", light.CanvasBg, dark.CanvasBg)
	}
	if light.NavPillBg != s.Hex("#111114") || dark.NavPillBg != s.Hex("#F2F4F8") {
		t.Fatalf("NavPillBg mismatch: light=%v dark=%v", light.NavPillBg, dark.NavPillBg)
	}
	if light.NavActiveIcon != s.RGB(255, 255, 255) || dark.NavActiveIcon != s.Hex("#0E1015") {
		t.Fatalf("NavActiveIcon mismatch: light=%v dark=%v", light.NavActiveIcon, dark.NavActiveIcon)
	}
	if light.NavInactiveIcon != s.Hex("#27272A") || dark.NavInactiveIcon != s.Hex("#A8B0C0") {
		t.Fatalf("NavInactiveIcon mismatch: light=%v dark=%v", light.NavInactiveIcon, dark.NavInactiveIcon)
	}
	if light.UrgentAccent != s.Hex("#C2410C") || dark.UrgentAccent != s.Hex("#F97316") {
		t.Fatalf("UrgentAccent mismatch: light=%v dark=%v", light.UrgentAccent, dark.UrgentAccent)
	}
	if light.Success != s.Hex("#15803D") || dark.Success != s.Hex("#4ADE80") {
		t.Fatalf("Success mismatch: light=%v dark=%v", light.Success, dark.Success)
	}
	if light.Danger != s.Hex("#C62828") || dark.Danger != s.Hex("#F87171") {
		t.Fatalf("Danger mismatch: light=%v dark=%v", light.Danger, dark.Danger)
	}
	if light.TileGlassAlpha != 0.74 || dark.TileGlassAlpha != 0.80 {
		t.Fatalf("TileGlassAlpha mismatch: light=%v dark=%v", light.TileGlassAlpha, dark.TileGlassAlpha)
	}
	if light.DeckGlassAlpha != 0.54 || dark.DeckGlassAlpha != 0.74 {
		t.Fatalf("DeckGlassAlpha mismatch: light=%v dark=%v", light.DeckGlassAlpha, dark.DeckGlassAlpha)
	}
	if light.TileSheenAlpha != 0.45 || dark.TileSheenAlpha != 0.10 {
		t.Fatalf("TileSheenAlpha mismatch: light=%v dark=%v", light.TileSheenAlpha, dark.TileSheenAlpha)
	}
	if light.TileRimAlpha != 0.85 || dark.TileRimAlpha != 0.22 {
		t.Fatalf("TileRimAlpha mismatch: light=%v dark=%v", light.TileRimAlpha, dark.TileRimAlpha)
	}
	if light.AmbientGlowScale != 0.40 || dark.AmbientGlowScale != 0.44 {
		t.Fatalf("AmbientGlowScale mismatch: light=%v dark=%v", light.AmbientGlowScale, dark.AmbientGlowScale)
	}

	if l, d, ok := C.NavPillBg.Pair(); !ok || l != light.NavPillBg || d != dark.NavPillBg {
		t.Fatalf("Adaptive NavPillBg pair mismatch: ok=%v l=%v d=%v", ok, l, d)
	}
}

func TestCourseTonesAndBackwardCompat(t *testing.T) {
	if len(CourseTones) != 8 {
		t.Fatalf("CourseTones len = %d, want 8", len(CourseTones))
	}
	if len(CoursePalette) != 8 {
		t.Fatalf("CoursePalette len = %d, want 8", len(CoursePalette))
	}

	// Verify exact Android 8-tone tint & content tokens.
	if CourseTones[0].Tint != s.Hex("#5B8DB8") || CourseTones[0].ContentFor(false) != s.Hex("#173149") || CourseTones[0].ContentFor(true) != s.Hex("#EAF4FF") {
		t.Fatalf("Tone 0 (Mist Blue) mismatch: %+v", CourseTones[0])
	}
	if CourseTones[7].Tint != s.Hex("#7D8696") || CourseTones[7].ContentFor(false) != s.Hex("#222731") || CourseTones[7].ContentFor(true) != s.Hex("#F0F3F9") {
		t.Fatalf("Tone 7 (Slate Stone) mismatch: %+v", CourseTones[7])
	}

	// ToneAt wrap-around and negative indices.
	if ToneAt(8) != CourseTones[0] || ToneAt(-1) != CourseTones[7] || ToneAt(-9) != CourseTones[7] {
		t.Fatal("ToneAt failed wrap-around handling")
	}

	// BaseFor & ContainerFor sanity.
	baseLight := CourseTones[0].BaseFor(false)
	baseDark := CourseTones[0].BaseFor(true)
	if baseLight.A != 255 || baseDark.A != 255 {
		t.Fatalf("BaseFor must be opaque: light=%+v dark=%+v", baseLight, baseDark)
	}
	if baseLight.R <= baseDark.R {
		t.Fatalf("expected light base brighter than dark base: light=%+v dark=%+v", baseLight, baseDark)
	}
	contLight := CourseTones[0].ContainerFor(false)
	contDark := CourseTones[0].ContainerFor(true)
	if contLight.A == 255 || contDark.A == 255 || contLight.A >= contDark.A {
		t.Fatalf("ContainerFor alpha mismatch: light=%+v dark=%+v", contLight, contDark)
	}

	// CourseToneKey fallback.
	if got := CourseToneKey(" CS101 ", "数据结构"); got != "CS101" {
		t.Fatalf("CourseToneKey code = %q, want CS101", got)
	}
	if got := CourseToneKey("   ", " 通信原理 "); got != "通信原理" {
		t.Fatalf("CourseToneKey fallback = %q, want 通信原理", got)
	}

	// CourseToneIndexMap deterministic sorted assignment with dedup and wrap-around.
	idxMap := CourseToneIndexMap([]string{"k9", "k2", "k1", "k2", "", "k3", "k4", "k5", "k6", "k7", "k8"})
	if len(idxMap) != 9 {
		t.Fatalf("CourseToneIndexMap len = %d, want 9", len(idxMap))
	}
	if idxMap["k1"] != 0 || idxMap["k2"] != 1 || idxMap["k8"] != 7 || idxMap["k9"] != 0 {
		t.Fatalf("CourseToneIndexMap unexpected order: %+v", idxMap)
	}

	// Backward-compatible CourseColor backed by CourseTones.
	sw1 := CourseColor("通信原理")
	sw2 := CourseColor("通信原理")
	if sw1 != sw2 {
		t.Fatal("CourseColor is not deterministic")
	}
}

func TestAmbientGlowsAndShellConstants(t *testing.T) {
	if len(AmbientGlows) != 3 {
		t.Fatalf("AmbientGlows len = %d, want 3", len(AmbientGlows))
	}
	if AmbientGlows[0].ToneIndex != 0 || AmbientGlows[1].ToneIndex != 3 || AmbientGlows[2].ToneIndex != 1 {
		t.Fatalf("unexpected AmbientGlows tone indices: %+v", AmbientGlows)
	}
	if SidebarRailWidth != 70 || SidebarCollapsedWidth != 70 || TopBarHeight != 44 ||
		InspectorWidth != 360 || InspectorBreakpoint != 1100 || VerticalBreakpoint != 560 {
		t.Fatalf("shell layout constants mismatch")
	}
}

func TestBuildThemeConfig(t *testing.T) {
	for _, dark := range []bool{false, true} {
		th := BuildTheme(dark)
		if th.Dark != dark {
			t.Fatalf("BuildTheme(%v).Dark = %v", dark, th.Dark)
		}
		if th.TooltipDelay != 400*time.Millisecond {
			t.Fatalf("TooltipDelay = %v, want 400ms", th.TooltipDelay)
		}
		if th.TooltipWarm != 400*time.Millisecond {
			t.Fatalf("TooltipWarm = %v, want 400ms", th.TooltipWarm)
		}
		sb := th.ScrollbarStyle
		if sb.TrackWidth != 16 || sb.ThumbWidth != 4 || sb.MinLength != 32 || sb.MaxLengthRatio != 0.4 {
			t.Fatalf("unexpected ScrollbarStyle: %+v", sb)
		}
	}
}

func TestResolveDarkAndTabular(t *testing.T) {
	if ResolveDark(domain.ThemeLight, true) {
		t.Fatal("ThemeLight must stay light")
	}
	if !ResolveDark(domain.ThemeDark, false) {
		t.Fatal("ThemeDark must stay dark")
	}
	if !ResolveDark(domain.ThemeSystem, true) || ResolveDark(domain.ThemeSystem, false) {
		t.Fatal("ThemeSystem must follow systemDark")
	}
	res := s.Resolve(Tabular())
	if res.FontFeatures() != "tnum" {
		t.Fatalf("Tabular FontFeatures = %q, want tnum", res.FontFeatures())
	}

	tt := ui.NewTester(func() {
		ApplyTheme(domain.ThemeDark)
		ui.Text("95.5").Style(Tabular())
	}, 200, 100)
	t.Cleanup(tt.Close)
	if !tt.HasText("95.5") {
		t.Fatal("expected numeric text rendered")
	}
}
