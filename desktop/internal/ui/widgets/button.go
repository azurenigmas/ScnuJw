package widgets

import (
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ButtonVariant selects one of the five tactile button tiers (Vibe Design Tips No.001).
type ButtonVariant uint8

const (
	VariantPrimary ButtonVariant = iota
	VariantSecondary
	VariantTertiary
	VariantGhost
	VariantText
)

// ButtonSize selects a 4px-grid aligned button size.
type ButtonSize uint8

const (
	SizeMD ButtonSize = iota // 14px font -> 40 DIP height, 12 DIP radius
	SizeSM                   // 12px font -> 32 DIP height, 8 DIP radius
	SizeLG                   // 16px font -> 44 DIP height, 12 DIP radius
)

// ButtonOptions configures Button.
type ButtonOptions struct {
	Variant   ButtonVariant
	Size      ButtonSize
	Icon      string      // optional Kubai line icon name
	Label     string      // accessible label; defaults to text
	Tooltip   string      // optional tooltip (recommended for icon-only buttons)
	Disabled  func() bool // optional reactive disabled check
	Loading   func() bool // optional reactive loading state (locks width, No.028)
	FullWidth bool
}

// IconButtonOptions configures IconButtonWith.
type IconButtonOptions struct {
	Icon     string
	Tooltip  string
	Label    string
	Variant  ButtonVariant
	Size     ButtonSize
	Spinning func() bool
	Disabled func() bool
	BadgeDot func() bool
}

// Package-scoped gradients so MyGo's pointer-equality gradient cache stays stable.
var (
	gradPrimaryRest = ui.LinearGradient{
		From:  theme.C.BtnPrimaryTop,
		To:    theme.C.BtnPrimaryBottom,
		Angle: 180,
	}
	gradPrimaryPressed = ui.LinearGradient{
		From:  theme.C.BtnPrimaryBottom,
		To:    theme.C.BtnPrimaryTop,
		Angle: 180,
	}
)

// Lean 1-layer shadow on primary CTA only; Secondary/Tertiary use crisp tonal
// surfaces + hairline borders so scrolling lists incur zero OpShadow blur passes.
var (
	shadowPrimaryRest = []s.BoxShadow{
		{Y: 1, Blur: 4, Color: s.RGBA(15, 23, 42, 0.16)},
	}
	shadowPrimaryHover = []s.BoxShadow{
		{Y: 2, Blur: 6, Color: s.RGBA(15, 23, 42, 0.22)},
	}
	shadowPrimaryPressed = []s.BoxShadow{
		{Y: 0, Blur: 2, Color: s.RGBA(15, 23, 42, 0.12)},
	}
)

type btnMetrics struct {
	fontSize float32
	height   float32
	padX     float32
	radius   float32
	iconSize float32
	gap      float32
}

func sizeMetrics(sz ButtonSize) btnMetrics {
	switch sz {
	case SizeSM:
		return btnMetrics{fontSize: 12, height: 32, padX: 12, radius: theme.RadiusSM, iconSize: 15, gap: 6}
	case SizeLG:
		return btnMetrics{fontSize: 16, height: 44, padX: 20, radius: theme.RadiusMD, iconSize: 18, gap: 8}
	default:
		return btnMetrics{fontSize: 14, height: 40, padX: 16, radius: theme.RadiusMD, iconSize: 16, gap: 7}
	}
}

func variantStyle(v ButtonVariant) s.Attr {
	switch v {
	case VariantPrimary:
		return s.Of(
			ui.GradientFill(gradPrimaryRest),
			s.BorderWidth(1),
			s.BorderColor(theme.C.BtnPrimaryBorder),
			s.TextColor(theme.C.BtnPrimaryText),
			s.Shadow(shadowPrimaryRest),
			s.Hover(
				s.Shadow(shadowPrimaryHover),
				s.Opacity(0.95),
			),
			s.Pressed(
				s.Y(1),
				ui.GradientFill(gradPrimaryPressed),
				s.Shadow(shadowPrimaryPressed),
			),
		)
	case VariantSecondary:
		return s.Of(
			s.Background(theme.C.CardSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.C.BtnSecondaryBorder),
			s.TextColor(theme.C.BtnSecondaryText),
			s.Hover(
				s.Background(theme.C.StackSurface1),
			),
			s.Pressed(
				s.Y(1),
				s.Background(theme.C.StackSurface2),
			),
		)
	case VariantTertiary:
		return s.Of(
			s.Background(theme.C.StackSurface1),
			s.BorderWidth(1),
			s.BorderColor(theme.C.BtnTertiaryBorder),
			s.TextColor(theme.C.BtnTertiaryText),
			s.Hover(
				s.Background(theme.C.StackSurface2),
			),
			s.Pressed(
				s.Y(1),
				s.Background(theme.C.ControlTrack),
			),
		)
	case VariantGhost:
		return s.Of(
			s.Background(s.Transparent),
			s.BorderWidth(1),
			s.BorderColor(s.Transparent),
			s.TextColor(theme.C.TextPrimary),
			s.Hover(
				s.Background(theme.C.GlassControl),
			),
			s.Pressed(
				s.Y(1),
				s.Background(theme.C.GlassSelected),
			),
		)
	default: // VariantText
		return s.Of(
			s.Background(s.Transparent),
			s.BorderWidth(0),
			s.TextColor(theme.C.TextSecondary),
			s.Hover(
				s.TextColor(theme.C.TextPrimary),
			),
			s.Pressed(
				s.Y(1),
				s.Opacity(0.75),
			),
		)
	}
}

// Button builds a tactile five-tier button (No.001) with optional Kubai icon
// and width-locked loading spinner (No.028). Spinner ui.Loop is created strictly
// inside ui.Show(opts.Loading, ...) so idle buttons consume zero frames.
func Button(text string, opts ButtonOptions, onClick func()) ui.Element {
	m := sizeMetrics(opts.Size)
	label := opts.Label
	if label == "" {
		label = text
	}
	base := s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(m.gap),
		s.Height(m.height),
		s.Padding(0, m.padX),
		s.Radius(m.radius),
		s.FontSize(m.fontSize),
		s.FontWeight(s.Medium),
		s.Cursor(s.CursorPointer),
		s.NoWrap(true),
		s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)),
		variantStyle(opts.Variant),
		ui.Animate(motion.ButtonTransition()),
	)
	if opts.FullWidth {
		base = s.Of(base, s.Width(s.Fill))
	}

	el := ui.Box().
		Role(ui.RoleButton).
		Focusable().
		Label(label).
		Style(base)

	if opts.Tooltip != "" {
		el.Tooltip(opts.Tooltip)
	}

	isDisabled := func() bool {
		if opts.Disabled != nil && opts.Disabled() {
			return true
		}
		if opts.Loading != nil && opts.Loading() {
			return true
		}
		return false
	}
	if opts.Disabled != nil || opts.Loading != nil {
		el.Disabled(isDisabled)
	}

	if onClick != nil {
		el.OnClick(func() {
			if !isDisabled() {
				onClick()
			}
		})
	}

	el.Children(func() {
		if opts.Loading == nil {
			if opts.Icon != "" {
				ui.Icon(icons.Line(opts.Icon)).Style(s.Size(m.iconSize))
			}
			if text != "" {
				ui.Text(text).Style(s.NoWrap(true))
			}
			return
		}

		// Lock width (No.028): render content invisibly while loading and
		// overlay the centered spinner so button geometry never jumps.
		ui.Box().Style(s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Row().Style(
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Gap(m.gap),
				s.Dynamic(func() s.Attr {
					if opts.Loading() {
						return s.Opacity(0)
					}
					return s.Opacity(1)
				}),
			).Children(func() {
				if opts.Icon != "" {
					ui.Icon(icons.Line(opts.Icon)).Style(s.Size(m.iconSize))
				}
				if text != "" {
					ui.Text(text).Style(s.NoWrap(true))
				}
			})
			ui.Show(opts.Loading, func() {
				spin := ui.Loop(640*time.Millisecond, ui.Linear)
				ui.Icon(icons.Line("rotate-cw")).Style(
					s.Position(s.Absolute),
					s.Size(m.iconSize),
					ui.LivePose(func() s.Transform {
						return s.Transform{Rotate: 360 * spin.Get()}
					}),
				)
			})
		})
	})

	return el
}

// IconButton creates a minimal ghost icon-only button with required Label and Tooltip.
func IconButton(iconName, tooltip string, onClick func()) ui.Element {
	return IconButtonWith(IconButtonOptions{
		Icon:    iconName,
		Tooltip: tooltip,
		Label:   tooltip,
		Variant: VariantGhost,
		Size:    SizeSM,
	}, onClick)
}

// IconButtonWith creates an icon-only button supporting spinning state and badge dot.
// Spinner ui.Loop is instantiated strictly inside ui.Show(opts.Spinning, ...) so idle
// icon buttons request zero animation frames.
func IconButtonWith(opts IconButtonOptions, onClick func()) ui.Element {
	m := sizeMetrics(opts.Size)
	boxSize := m.height
	label := opts.Label
	if label == "" {
		label = opts.Tooltip
	}
	base := s.Of(
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Size(boxSize),
		s.Radius(m.radius),
		s.Cursor(s.CursorPointer),
		s.Disabled(s.Opacity(0.45), s.Cursor(s.CursorDefault)),
		variantStyle(opts.Variant),
		ui.Animate(motion.ButtonTransition()),
	)
	el := ui.Box().
		Role(ui.RoleButton).
		Focusable().
		Label(label).
		Style(base)

	if opts.Tooltip != "" {
		el.Tooltip(opts.Tooltip)
	}
	if opts.Disabled != nil {
		el.Disabled(opts.Disabled)
	}
	if onClick != nil {
		el.OnClick(func() {
			if opts.Disabled == nil || !opts.Disabled() {
				onClick()
			}
		})
	}

	el.Children(func() {
		if opts.Spinning == nil {
			ui.Icon(icons.Line(opts.Icon)).Style(s.Size(m.iconSize + 2))
		} else {
			ui.Show(opts.Spinning, func() {
				spin := ui.Loop(640*time.Millisecond, ui.Linear)
				ui.Icon(icons.Line(opts.Icon)).Style(
					s.Size(m.iconSize+2),
					ui.LivePose(func() s.Transform {
						return s.Transform{Rotate: 360 * spin.Get()}
					}),
				)
			}, func() {
				ui.Icon(icons.Line(opts.Icon)).Style(s.Size(m.iconSize + 2))
			})
		}

		if opts.BadgeDot != nil {
			// Reserve slot so layout never shifts when unread dot toggles (No.028).
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Top(6),
				s.Right(6),
				s.Size(7),
				s.Radius(4),
				s.Background(theme.C.UrgentAccent),
				s.Dynamic(func() s.Attr {
					if opts.BadgeDot() {
						return s.Opacity(1)
					}
					return s.Opacity(0)
				}),
				ui.Animate(motion.CardHover()),
			)
		}
	})

	return el
}
