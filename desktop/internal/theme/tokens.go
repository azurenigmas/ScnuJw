package theme

import (
	"hash/fnv"
	"math"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
)

// Palette holds the complete three-tier depth color tokens ported 1:1 from
// Android ColorTokens.kt (CanvasBg -> CardSurface -> StackSurface1/2).
type Palette struct {
	IsDark bool

	CanvasBg       s.Color
	SwitchOn       s.Color
	SwitchThumb    s.Color
	SwitchTrackOff s.Color

	CardSurface   s.Color
	GlassRow      s.Color
	GlassControl  s.Color
	GlassPanel    s.Color
	GlassSelected s.Color
	GlassSurface  s.Color

	Ink             s.Color
	OnInk           s.Color
	NavPillBg       s.Color
	NavActiveIcon   s.Color
	NavInactiveIcon s.Color

	StackSurface1 s.Color
	StackSurface2 s.Color
	ControlTrack  s.Color
	TabInactive   s.Color
	ButtonMuted   s.Color
	ChipBorder    s.Color

	TextPrimary   s.Color
	TextSecondary s.Color
	TextTertiary  s.Color
	TextMeta      s.Color
	TextTag       s.Color

	Hairline     s.Color
	HairlineSoft s.Color
	CardStroke   s.Color
	RimHighlight s.Color

	UrgentAccent s.Color
	Success      s.Color
	Danger       s.Color
	PendingDot   s.Color
	PanelDim     s.Color

	// Tactile button neutral ramp (No.001)
	BtnPrimaryTop    s.Color
	BtnPrimaryBottom s.Color
	BtnPrimaryBorder s.Color
	BtnPrimaryText   s.Color

	BtnSecondaryTop    s.Color
	BtnSecondaryBottom s.Color
	BtnSecondaryBorder s.Color
	BtnSecondaryText   s.Color

	BtnTertiaryTop    s.Color
	BtnTertiaryBottom s.Color
	BtnTertiaryBorder s.Color
	BtnTertiaryText   s.Color

	TileGlassAlpha   float32
	DeckGlassAlpha   float32
	TileSheenAlpha   float32
	TileRimAlpha     float32
	AmbientGlowScale float32
}

// LightPalette mirrors LightScnuColors from Android ColorTokens.kt.
var LightPalette = Palette{
	IsDark: false,

	CanvasBg:       s.Hex("#F6F7FA"),
	SwitchOn:       s.Hex("#2C2C2E"),
	SwitchThumb:    s.RGB(255, 255, 255),
	SwitchTrackOff: s.RGBA(0, 0, 0, 0.10),

	CardSurface:   s.Hex("#FFFFFF"),
	GlassRow:      s.RGBA(255, 255, 255, 0.82),
	GlassControl:  s.RGBA(0, 0, 0, 0.045),
	GlassPanel:    s.RGBA(250, 250, 250, 0.56),
	GlassSelected: s.RGBA(0, 0, 0, 0.065),
	GlassSurface:  s.Hex("#FCFCFE"),

	Ink:             s.Hex("#111111"),
	OnInk:           s.RGB(255, 255, 255),
	NavPillBg:       s.Hex("#111114"),
	NavActiveIcon:   s.RGB(255, 255, 255),
	NavInactiveIcon: s.Hex("#27272A"),

	StackSurface1: s.Hex("#F0F1F5"),
	StackSurface2: s.Hex("#E6E8EE"),
	ControlTrack:  s.Hex("#ECEEF3"),
	TabInactive:   s.Hex("#E9EBF0"),
	ButtonMuted:   s.Hex("#ECEEF3"),
	ChipBorder:    s.Hex("#DFE2E8"),

	TextPrimary:   s.Hex("#111111"),
	TextSecondary: s.Hex("#565864"),
	TextTertiary:  s.Hex("#636672"),
	TextMeta:      s.Hex("#686B77"),
	TextTag:       s.Hex("#3F424D"),

	Hairline:     s.RGBA(0, 0, 0, 0.065),
	HairlineSoft: s.RGBA(0, 0, 0, 0.045),
	CardStroke:   s.RGBA(0, 0, 0, 0.055),
	RimHighlight: s.RGBA(255, 255, 255, 0.72),

	UrgentAccent: s.Hex("#C2410C"),
	Success:      s.Hex("#15803D"),
	Danger:       s.Hex("#C62828"),
	PendingDot:   s.Hex("#C4C4C8"),
	PanelDim:     s.RGBA(41, 41, 58, 0.22),

	// No.001 neutral tactile button stops (light)
	BtnPrimaryTop:    s.Hex("#404859"),
	BtnPrimaryBottom: s.Hex("#273042"),
	BtnPrimaryBorder: s.Hex("#12161F"),
	BtnPrimaryText:   s.RGB(255, 255, 255),

	BtnSecondaryTop:    s.Hex("#FFFFFF"),
	BtnSecondaryBottom: s.Hex("#F4F5F7"),
	BtnSecondaryBorder: s.RGBA(15, 23, 42, 0.14),
	BtnSecondaryText:   s.Hex("#111111"),

	BtnTertiaryTop:    s.Hex("#F3F4F6"),
	BtnTertiaryBottom: s.Hex("#E7E9EC"),
	BtnTertiaryBorder: s.RGBA(15, 23, 42, 0.10),
	BtnTertiaryText:   s.Hex("#27272A"),

	TileGlassAlpha:   0.74,
	DeckGlassAlpha:   0.54,
	TileSheenAlpha:   0.45,
	TileRimAlpha:     0.85,
	AmbientGlowScale: 0.40,
}

// DarkPalette mirrors DarkScnuColors from Android ColorTokens.kt.
var DarkPalette = Palette{
	IsDark: true,

	CanvasBg:       s.Hex("#0E1015"),
	SwitchOn:       s.Hex("#E4E8F0"),
	SwitchThumb:    s.Hex("#0E1015"),
	SwitchTrackOff: s.RGBA(255, 255, 255, 0.14),

	CardSurface:   s.Hex("#181C26"),
	GlassRow:      s.RGBA(27, 32, 44, 0.78),
	GlassControl:  s.RGBA(255, 255, 255, 0.07),
	GlassPanel:    s.RGBA(26, 31, 43, 0.68),
	GlassSelected: s.RGBA(255, 255, 255, 0.11),
	GlassSurface:  s.Hex("#1A1F2B"),

	Ink:             s.Hex("#F2F4F8"),
	OnInk:           s.Hex("#0E1015"),
	NavPillBg:       s.Hex("#F2F4F8"),
	NavActiveIcon:   s.Hex("#0E1015"),
	NavInactiveIcon: s.Hex("#A8B0C0"),

	StackSurface1: s.Hex("#1E2330"),
	StackSurface2: s.Hex("#252B3A"),
	ControlTrack:  s.Hex("#232836"),
	TabInactive:   s.Hex("#1C202B"),
	ButtonMuted:   s.Hex("#222735"),
	ChipBorder:    s.RGBA(255, 255, 255, 0.12),

	TextPrimary:   s.Hex("#F2F4F8"),
	TextSecondary: s.Hex("#A8B0C0"),
	TextTertiary:  s.Hex("#838B9C"),
	TextMeta:      s.Hex("#8E96A8"),
	TextTag:       s.Hex("#C6CDDB"),

	Hairline:     s.RGBA(255, 255, 255, 0.09),
	HairlineSoft: s.RGBA(255, 255, 255, 0.06),
	CardStroke:   s.RGBA(255, 255, 255, 0.08),
	RimHighlight: s.RGBA(255, 255, 255, 0.16),

	UrgentAccent: s.Hex("#F97316"),
	Success:      s.Hex("#4ADE80"),
	Danger:       s.Hex("#F87171"),
	PendingDot:   s.Hex("#4E5668"),
	PanelDim:     s.RGBA(5, 7, 11, 0.56),

	// No.001 neutral tactile button stops (dark)
	BtnPrimaryTop:    s.Hex("#F2F4F8"),
	BtnPrimaryBottom: s.Hex("#DCE1EB"),
	BtnPrimaryBorder: s.RGBA(255, 255, 255, 0.28),
	BtnPrimaryText:   s.Hex("#0E1015"),

	BtnSecondaryTop:    s.Hex("#2B3242"),
	BtnSecondaryBottom: s.Hex("#212734"),
	BtnSecondaryBorder: s.RGBA(255, 255, 255, 0.14),
	BtnSecondaryText:   s.Hex("#F2F4F8"),

	BtnTertiaryTop:    s.Hex("#232936"),
	BtnTertiaryBottom: s.Hex("#1B202B"),
	BtnTertiaryBorder: s.RGBA(255, 255, 255, 0.09),
	BtnTertiaryText:   s.Hex("#C6CDDB"),

	TileGlassAlpha:   0.80,
	DeckGlassAlpha:   0.74,
	TileSheenAlpha:   0.10,
	TileRimAlpha:     0.22,
	AmbientGlowScale: 0.44,
}

// AmbientGlow describes one radial ambient glow lobe painted over CanvasBg,
// matching Android AmbientBackground.kt 1:1.
type AmbientGlow struct {
	ToneIndex   int
	CenterX     float32
	CenterY     float32
	RadiusScale float32
	AlphaWeight float32
}

// AmbientGlows defines the 3-point radial ambient glow specification.
var AmbientGlows = []AmbientGlow{
	{ToneIndex: 0, CenterX: 0.92, CenterY: 0.10, RadiusScale: 0.70, AlphaWeight: 0.52}, // Top-Right Mist Blue
	{ToneIndex: 3, CenterX: 0.02, CenterY: 0.46, RadiusScale: 0.62, AlphaWeight: 0.42}, // Mid-Left Lavender
	{ToneIndex: 1, CenterX: 0.86, CenterY: 0.88, RadiusScale: 0.66, AlphaWeight: 0.46}, // Bottom-Right Sage Green
}

// CourseTone represents one course tone from Android Theme.kt CoursePalette.
type CourseTone struct {
	Tint         s.Color
	LightContent s.Color
	DarkContent  s.Color
}

// ContentFor returns the high-contrast foreground color for the given appearance.
func (t CourseTone) ContentFor(dark bool) s.Color {
	if dark {
		return t.DarkContent
	}
	return t.LightContent
}

// BaseFor returns the opaque frosted-glass base color for the given appearance:
// Light blends #FFFFFF toward Tint at 0.18; Dark blends #161A24 toward Tint at 0.34.
func (t CourseTone) BaseFor(dark bool) s.Color {
	if dark {
		return blendSRGB(s.Hex("#161A24"), t.Tint, 0.34)
	}
	return blendSRGB(s.RGB(255, 255, 255), t.Tint, 0.18)
}

// ContainerFor returns the translucent container fill (alpha 0.22 light / 0.28 dark).
func (t CourseTone) ContainerFor(dark bool) s.Color {
	if dark {
		return t.Tint.Alpha(0.28)
	}
	return t.Tint.Alpha(0.22)
}

func blendSRGB(bg, fg s.Color, alpha float32) s.Color {
	lerp := func(a, b uint8) uint8 {
		v := float32(a) + (float32(b)-float32(a))*alpha
		if v <= 0 {
			return 0
		}
		if v >= 255 {
			return 255
		}
		return uint8(math.Round(float64(v)))
	}
	return s.RGB(lerp(bg.R, fg.R), lerp(bg.G, fg.G), lerp(bg.B, fg.B))
}

// CourseTones provides the exact 8-tone course palette ported 1:1 from Android Theme.kt.
var CourseTones = [8]CourseTone{
	{Tint: s.Hex("#5B8DB8"), LightContent: s.Hex("#173149"), DarkContent: s.Hex("#EAF4FF")}, // 0: Mist Blue
	{Tint: s.Hex("#5FA37A"), LightContent: s.Hex("#173824"), DarkContent: s.Hex("#E8FAF0")}, // 1: Sage Green
	{Tint: s.Hex("#D08A5B"), LightContent: s.Hex("#47270F"), DarkContent: s.Hex("#FFEFE3")}, // 2: Terracotta
	{Tint: s.Hex("#8C7BC4"), LightContent: s.Hex("#2A214B"), DarkContent: s.Hex("#F2EEFF")}, // 3: Lavender
	{Tint: s.Hex("#C9A54A"), LightContent: s.Hex("#3F310B"), DarkContent: s.Hex("#FFF5D9")}, // 4: Flax
	{Tint: s.Hex("#4FA6A6"), LightContent: s.Hex("#113636"), DarkContent: s.Hex("#E3FAFA")}, // 5: Glacier Teal
	{Tint: s.Hex("#C97A8C"), LightContent: s.Hex("#461B26"), DarkContent: s.Hex("#FFEBF0")}, // 6: Dried Rose
	{Tint: s.Hex("#7D8696"), LightContent: s.Hex("#222731"), DarkContent: s.Hex("#F0F3F9")}, // 7: Slate Stone
}

// ToneAt returns CourseTones[index mod 8], wrapping negative indices cleanly.
func ToneAt(index int) CourseTone {
	n := len(CourseTones)
	idx := ((index % n) + n) % n
	return CourseTones[idx]
}

// CourseToneKey returns the stable key for a course: trimmed course code,
// falling back to trimmed course name when code is empty.
func CourseToneKey(code, name string) string {
	if c := strings.TrimSpace(code); c != "" {
		return c
	}
	return strings.TrimSpace(name)
}

// CourseToneIndexMap deterministically assigns each unique non-empty key in
// sorted lexicographical order to a tone index in [0, 8), matching Android.
func CourseToneIndexMap(keys []string) map[string]int {
	if len(keys) == 0 {
		return map[string]int{}
	}
	seen := make(map[string]struct{}, len(keys))
	unique := make([]string, 0, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		unique = append(unique, k)
	}
	sort.Strings(unique)
	out := make(map[string]int, len(unique))
	for i, k := range unique {
		out[k] = i % len(CourseTones)
	}
	return out
}

// CourseSwatch represents one course color pair backed by CourseTones for
// backward-compatible callers (e.g. course badges and list accents).
type CourseSwatch struct {
	LightBG     s.Color
	LightStroke s.Color
	LightText   s.Color
	DarkBG      s.Color
	DarkStroke  s.Color
	DarkText    s.Color
}

func swatchFromTone(t CourseTone) CourseSwatch {
	return CourseSwatch{
		LightBG:     t.BaseFor(false),
		LightStroke: t.Tint.Alpha(0.32),
		LightText:   t.LightContent,
		DarkBG:      t.BaseFor(true),
		DarkStroke:  t.Tint.Alpha(0.38),
		DarkText:    t.DarkContent,
	}
}

// CoursePalette provides the 8-swatch palette derived from CourseTones.
var CoursePalette = func() [8]CourseSwatch {
	var out [8]CourseSwatch
	for i, tone := range CourseTones {
		out[i] = swatchFromTone(tone)
	}
	return out
}()

// CourseColor returns a deterministic swatch backed by CourseTones (FNV-32a mod 8).
func CourseColor(key string) CourseSwatch {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	idx := int(h.Sum32()) % len(CourseTones)
	if idx < 0 {
		idx = -idx
	}
	return CoursePalette[idx]
}

// Colors returns the concrete Palette for light or dark appearance.
func Colors(dark bool) Palette {
	if dark {
		return DarkPalette
	}
	return LightPalette
}

// Adaptive returns a Palette whose fields are s.LightDark pairs so styles
// automatically follow the active window theme without rebuilding bindings.
func Adaptive() Palette {
	ld := func(l, d s.Color) s.Color { return s.LightDark(l, d) }
	return Palette{
		CanvasBg:           ld(LightPalette.CanvasBg, DarkPalette.CanvasBg),
		SwitchOn:           ld(LightPalette.SwitchOn, DarkPalette.SwitchOn),
		SwitchThumb:        ld(LightPalette.SwitchThumb, DarkPalette.SwitchThumb),
		SwitchTrackOff:     ld(LightPalette.SwitchTrackOff, DarkPalette.SwitchTrackOff),
		CardSurface:        ld(LightPalette.CardSurface, DarkPalette.CardSurface),
		GlassRow:           ld(LightPalette.GlassRow, DarkPalette.GlassRow),
		GlassControl:       ld(LightPalette.GlassControl, DarkPalette.GlassControl),
		GlassPanel:         ld(LightPalette.GlassPanel, DarkPalette.GlassPanel),
		GlassSelected:      ld(LightPalette.GlassSelected, DarkPalette.GlassSelected),
		GlassSurface:       ld(LightPalette.GlassSurface, DarkPalette.GlassSurface),
		Ink:                ld(LightPalette.Ink, DarkPalette.Ink),
		OnInk:              ld(LightPalette.OnInk, DarkPalette.OnInk),
		NavPillBg:          ld(LightPalette.NavPillBg, DarkPalette.NavPillBg),
		NavActiveIcon:      ld(LightPalette.NavActiveIcon, DarkPalette.NavActiveIcon),
		NavInactiveIcon:    ld(LightPalette.NavInactiveIcon, DarkPalette.NavInactiveIcon),
		StackSurface1:      ld(LightPalette.StackSurface1, DarkPalette.StackSurface1),
		StackSurface2:      ld(LightPalette.StackSurface2, DarkPalette.StackSurface2),
		ControlTrack:       ld(LightPalette.ControlTrack, DarkPalette.ControlTrack),
		TabInactive:        ld(LightPalette.TabInactive, DarkPalette.TabInactive),
		ButtonMuted:        ld(LightPalette.ButtonMuted, DarkPalette.ButtonMuted),
		ChipBorder:         ld(LightPalette.ChipBorder, DarkPalette.ChipBorder),
		TextPrimary:        ld(LightPalette.TextPrimary, DarkPalette.TextPrimary),
		TextSecondary:      ld(LightPalette.TextSecondary, DarkPalette.TextSecondary),
		TextTertiary:       ld(LightPalette.TextTertiary, DarkPalette.TextTertiary),
		TextMeta:           ld(LightPalette.TextMeta, DarkPalette.TextMeta),
		TextTag:            ld(LightPalette.TextTag, DarkPalette.TextTag),
		Hairline:           ld(LightPalette.Hairline, DarkPalette.Hairline),
		HairlineSoft:       ld(LightPalette.HairlineSoft, DarkPalette.HairlineSoft),
		CardStroke:         ld(LightPalette.CardStroke, DarkPalette.CardStroke),
		RimHighlight:       ld(LightPalette.RimHighlight, DarkPalette.RimHighlight),
		UrgentAccent:       ld(LightPalette.UrgentAccent, DarkPalette.UrgentAccent),
		Success:            ld(LightPalette.Success, DarkPalette.Success),
		Danger:             ld(LightPalette.Danger, DarkPalette.Danger),
		PendingDot:         ld(LightPalette.PendingDot, DarkPalette.PendingDot),
		PanelDim:           ld(LightPalette.PanelDim, DarkPalette.PanelDim),
		BtnPrimaryTop:      ld(LightPalette.BtnPrimaryTop, DarkPalette.BtnPrimaryTop),
		BtnPrimaryBottom:   ld(LightPalette.BtnPrimaryBottom, DarkPalette.BtnPrimaryBottom),
		BtnPrimaryBorder:   ld(LightPalette.BtnPrimaryBorder, DarkPalette.BtnPrimaryBorder),
		BtnPrimaryText:     ld(LightPalette.BtnPrimaryText, DarkPalette.BtnPrimaryText),
		BtnSecondaryTop:    ld(LightPalette.BtnSecondaryTop, DarkPalette.BtnSecondaryTop),
		BtnSecondaryBottom: ld(LightPalette.BtnSecondaryBottom, DarkPalette.BtnSecondaryBottom),
		BtnSecondaryBorder: ld(LightPalette.BtnSecondaryBorder, DarkPalette.BtnSecondaryBorder),
		BtnSecondaryText:   ld(LightPalette.BtnSecondaryText, DarkPalette.BtnSecondaryText),
		BtnTertiaryTop:     ld(LightPalette.BtnTertiaryTop, DarkPalette.BtnTertiaryTop),
		BtnTertiaryBottom:  ld(LightPalette.BtnTertiaryBottom, DarkPalette.BtnTertiaryBottom),
		BtnTertiaryBorder:  ld(LightPalette.BtnTertiaryBorder, DarkPalette.BtnTertiaryBorder),
		BtnTertiaryText:    ld(LightPalette.BtnTertiaryText, DarkPalette.BtnTertiaryText),
	}
}

// Semantic adaptive palette ready for direct use in reusable style definitions.
var C = Adaptive()

// Concentric corner radius tokens (No.004: r_inner = r_outer - padding, 4px grid).
const (
	RadiusXL float32 = 24 // Dialogs, modals
	RadiusLG float32 = 16 // Cards, toast pills
	RadiusMD float32 = 12 // Panels, drawers, menus
	RadiusSM float32 = 8  // Controls, chips, rows
	RadiusXS float32 = 4  // Minimum corner radius
)

// Spacing tokens (No.033: group gap ~= 2 * item gap).
const (
	PadPage  float32 = 20
	GapGroup float32 = 16
	GapItem  float32 = 8
)

// Shell layout dimensions in DIPs.
const (
	SidebarRailWidth      float32 = 70
	SidebarWidth          float32 = 70
	SidebarCollapsedWidth float32 = 70
	TopBarHeight          float32 = 44
	InspectorWidth        float32 = 360
	InspectorBreakpoint   float32 = 1100
	VerticalBreakpoint    float32 = 560
	ScrollbarSafeInset    float32 = 16
)
