package theme

import (
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Default tooltip timings matching Vibe Design Tips No.025 (warm-start group).
const (
	DefaultTooltipDelay = 400 * time.Millisecond
	DefaultTooltipWarm  = 400 * time.Millisecond
)

// ResolveDark resolves whether dark mode should be active given the user's
// ThemeMode and the current desktop dark preference.
func ResolveDark(mode domain.ThemeMode, systemDark bool) bool {
	switch mode {
	case domain.ThemeLight:
		return false
	case domain.ThemeDark:
		return true
	default:
		return systemDark
	}
}

// DefaultScrollbarStyle returns the No.032 minimal scrollbar configuration:
// 16 DIP hit zone, 4 DIP resting thumb (expands toward 8 DIP on hover/drag),
// MinLength 32, MaxLengthRatio 0.4.
func DefaultScrollbarStyle(dark bool) ui.ScrollbarStyle {
	if dark {
		return ui.ScrollbarStyle{
			TrackWidth:     16,
			ThumbWidth:     4,
			Radius:         2,
			MinLength:      32,
			MaxLengthRatio: 0.4,
			Track:          s.Transparent,
			Thumb:          s.RGBA(242, 244, 248, 0.14),
			Hover:          s.RGBA(242, 244, 248, 0.24),
			Active:         s.RGBA(242, 244, 248, 0.34),
		}
	}
	return ui.ScrollbarStyle{
		TrackWidth:     16,
		ThumbWidth:     4,
		Radius:         2,
		MinLength:      32,
		MaxLengthRatio: 0.4,
		Track:          s.Transparent,
		Thumb:          s.RGBA(17, 17, 17, 0.12),
		Hover:          s.RGBA(17, 17, 17, 0.22),
		Active:         s.RGBA(17, 17, 17, 0.32),
	}
}

// HoverScrollbarStyle returns the expanded 8 DIP thumb variant with a faint track
// for containers that widen on pointer proximity (No.032: 4 -> 8 DIP).
func HoverScrollbarStyle(dark bool) ui.ScrollbarStyle {
	st := DefaultScrollbarStyle(dark)
	st.ThumbWidth = 8
	st.Radius = 4
	if dark {
		st.Track = s.RGBA(255, 255, 255, 0.04)
	} else {
		st.Track = s.RGBA(0, 0, 0, 0.035)
	}
	return st
}

// BuildTheme constructs a MyGo *ui.Theme mapped from ScnuJw's palette.
func BuildTheme(dark bool) *ui.Theme {
	p := Colors(dark)
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
	}

	t := *base
	t.Dark = dark
	t.Background = p.CanvasBg
	t.Surface = p.CardSurface
	t.SurfaceHover = p.StackSurface1
	t.SurfacePressed = p.StackSurface2
	t.Border = p.ChipBorder
	t.BorderStrong = p.Hairline
	t.Text = p.TextPrimary
	t.TextMuted = p.TextSecondary
	t.Accent = p.Ink
	t.AccentHover = p.BtnPrimaryTop
	t.AccentPressed = p.BtnPrimaryBottom
	t.AccentText = p.OnInk
	t.InactiveAccent = p.TextTertiary
	t.Danger = p.Danger
	t.Warning = p.UrgentAccent
	t.Success = p.Success
	t.Inverse = p.NavPillBg
	t.InverseText = p.NavActiveIcon
	t.Selection = p.Ink.Alpha(0.14)
	t.Focus = p.Ink.Alpha(0.45)
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	t.Radius = RadiusSM
	t.Spacing = 4
	t.FontSize = 14
	t.TooltipDelay = DefaultTooltipDelay
	t.TooltipWarm = DefaultTooltipWarm
	t.Scrollbar = DefaultScrollbarStyle(dark).Thumb
	t.ScrollbarWidth = 4
	t.ScrollbarStyle = DefaultScrollbarStyle(dark)
	if dark {
		t.Selection = p.Ink.Alpha(0.22)
		t.Focus = p.Ink.Alpha(0.55)
	}
	return &t
}

// ApplyTheme builds and applies the ui.Theme for mode on the current context,
// returning the built *ui.Theme.
func ApplyTheme(mode domain.ThemeMode) *ui.Theme {
	return ApplyThemeTo(ui.Current(), mode)
}

// ApplyThemeTo builds and applies the ui.Theme for mode on ctx, honoring
// desktop preferences (HighContrast, TextScale) while keeping ScnuJw's
// neutral ink accent, tooltip timings, and minimal scrollbar settings.
// For ThemeSystem, SetThemes registers both palettes so MyGo follows the
// system appearance automatically.
//
// Reads of ctx.Preferences/ctx.Theme are untracked so ApplyTheme may be called
// safely at view root or inside event handlers without triggering Untracked
// inspector warnings; use WatchTheme inside a view to react to preference changes.
func ApplyThemeTo(ctx *ui.Context, mode domain.ThemeMode) *ui.Theme {
	prefs := ui.Untrack(ctx.Preferences)
	applyPrefs := func(t *ui.Theme) *ui.Theme {
		if prefs.HighContrast {
			text := t.Resolve(t.Text)
			t.Border = t.Resolve(t.Border).Mix(text, 0.45)
			t.BorderStrong = t.Resolve(t.BorderStrong).Mix(text, 0.45)
			t.TextMuted = t.Resolve(t.TextMuted).Mix(text, 0.4)
			t.Focus.A = 255
			t.Scrollbar = t.Resolve(t.Scrollbar).Alpha(1.6)
		}
		if prefs.TextScale > 0 && prefs.TextScale != 1 {
			t.FontSize *= prefs.TextScale
		}
		return t
	}

	light := applyPrefs(BuildTheme(false))
	dark := applyPrefs(BuildTheme(true))

	switch mode {
	case domain.ThemeLight:
		ctx.SetTheme(light)
		return light
	case domain.ThemeDark:
		ctx.SetTheme(dark)
		return dark
	default:
		ctx.SetThemes(light, dark)
		if ui.Untrack(ctx.Theme).Dark {
			return dark
		}
		return light
	}
}

// WatchTheme reactively reapplies the theme whenever mode or desktop
// preferences (HighContrast, TextScale) change.
func WatchTheme(mode func() domain.ThemeMode) {
	c := ui.Current()
	ui.Effect(func() {
		_ = c.Preferences()
		ApplyThemeTo(c, mode())
	})
}

// Tabular enforces OpenType tabular lining numerals ("tnum") for scores, GPAs,
// credits, clock times, and countdowns so digits never jitter horizontally.
func Tabular() s.Attr {
	return s.FontFeatures("tnum")
}

// NumericStyle combines tabular numerals with single-line non-wrapping layout.
func NumericStyle() s.Attr {
	return s.Of(s.FontFeatures("tnum"), s.NoWrap(true))
}
