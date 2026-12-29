package widgets

import (
	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// EmptySize selects one of the four Vibe Design Tips No.022 empty-state tiers.
type EmptySize uint8

const (
	EmptyPage EmptySize = iota // 48px duotone centered around 40% height
	EmptyCard                  // 40x40 tile with 22px duotone icon + trailing ghost button
	EmptyRow                   // single muted line + optional inline action
	EmptyMenu                  // compact single muted line inside menus/popovers
)

// EmptyAction defines a verb action button attached to an empty state.
type EmptyAction struct {
	Label   string
	Primary bool
	OnClick func()
}

// EmptyState renders a calm, factual empty state with 300ms EaseOut entrance
// and 180ms EaseIn exit (No.022), using theme.C.* tokens exclusively.
func EmptyState(size EmptySize, iconName, title, desc string, actions ...EmptyAction) ui.Element {
	anim := s.Of(
		ui.Animate(motion.EmptyTransition()),
		s.Enter(s.Opacity(0), s.Y(6)),
		s.Exit(s.Opacity(0)),
	)

	switch size {
	case EmptyMenu:
		return ui.Box().Style(
			s.Width(s.Fill),
			s.Padding(10, 12),
			s.Align(s.Center),
			s.Justify(s.Center),
			anim,
		).Children(func() {
			ui.Text(title).Style(
				s.FontSize(12.5),
				s.TextColor(theme.C.TextTertiary),
				s.NoWrap(true),
			)
		})

	case EmptyRow:
		return ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(10, 12),
			s.Gap(8),
			s.Align(s.Center),
			anim,
		).Children(func() {
			if iconName != "" {
				ui.Icon(icons.Line(iconName)).Style(s.Size(14), s.TextColor(theme.C.TextTertiary))
			}
			ui.Text(title).Style(
				s.FontSize(13),
				s.TextColor(theme.C.TextTertiary),
				s.Grow(1),
			)
			for _, act := range actions {
				a := act
				Button(a.Label, ButtonOptions{
					Variant: VariantText,
					Size:    SizeSM,
				}, a.OnClick)
			}
		})

	case EmptyCard:
		return ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(14, 16),
			s.Gap(12),
			s.Align(s.Center),
			s.Radius(theme.RadiusLG),
			s.Background(theme.C.StackSurface1),
			anim,
		).Children(func() {
			ui.Box().Style(
				s.Size(40),
				s.Shrink(0),
				s.Radius(theme.RadiusMD),
				s.Background(theme.C.CardSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.C.CardStroke),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				if iconName != "" {
					ui.Icon(icons.Duotone(iconName)).Style(s.Size(22), s.TextColor(theme.C.TextTertiary))
				}
			})
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(title).Style(
					s.FontSize(13.5),
					s.FontWeight(s.Medium),
					s.TextColor(theme.C.TextPrimary),
				)
				if desc != "" {
					ui.Text(desc).Style(
						s.FontSize(12.5),
						s.TextColor(theme.C.TextSecondary),
					)
				}
			})
			for _, act := range actions {
				a := act
				v := VariantGhost
				if a.Primary {
					v = VariantPrimary
				}
				Button(a.Label, ButtonOptions{Variant: v, Size: SizeSM}, a.OnClick)
			}
		})

	default: // EmptyPage
		return ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Grow(1),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(24),
			s.Gap(12),
			anim,
		).Children(func() {
			if iconName != "" {
				ui.Icon(icons.Duotone(iconName)).Style(s.Size(48), s.TextColor(theme.C.TextTertiary))
			}
			ui.Column().Style(s.Align(s.Center), s.Gap(6), s.MaxWidth(360)).Children(func() {
				ui.Text(title).Style(
					s.FontSize(16),
					s.FontWeight(s.Semibold),
					s.TextColor(theme.C.TextPrimary),
				)
				if desc != "" {
					ui.Text(desc).Style(
						s.FontSize(13.5),
						s.TextColor(theme.C.TextSecondary),
						s.TextAlign(s.Center),
					)
				}
			})
			if len(actions) > 0 {
				ui.Row().Style(s.Gap(8), s.MarginTop(4), s.Align(s.Center)).Children(func() {
					for _, act := range actions {
						a := act
						v := VariantSecondary
						if a.Primary {
							v = VariantPrimary
						}
						Button(a.Label, ButtonOptions{Variant: v, Size: SizeMD}, a.OnClick)
					}
				})
			}
		})
	}
}
