package widgets

import (
	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// BadgeKind chooses the semantic tone for StatusBadge.
type BadgeKind uint8

const (
	BadgeNeutral BadgeKind = iota
	BadgeUrgent
	BadgeSuccess
	BadgeDanger
	BadgeInk
)

// StatusBadge renders a compact pill status badge with optional Kubai line icon.
// Uses adaptive theme.C.* tokens exclusively (zero hardcoded hex colors).
func StatusBadge(text, iconName string, kind BadgeKind) ui.Element {
	bg := theme.C.StackSurface1
	fg := theme.C.TextTag
	switch kind {
	case BadgeUrgent:
		bg = theme.C.UrgentAccent.Alpha(0.12)
		fg = theme.C.UrgentAccent
	case BadgeSuccess:
		bg = theme.C.Success.Alpha(0.12)
		fg = theme.C.Success
	case BadgeDanger:
		bg = theme.C.Danger.Alpha(0.12)
		fg = theme.C.Danger
	case BadgeInk:
		bg = theme.C.Ink
		fg = theme.C.OnInk
	}

	return ui.Row().Style(
		s.Align(s.Center),
		s.Gap(4),
		s.Height(22),
		s.Padding(0, 8),
		s.Radius(theme.RadiusSM),
		s.Background(bg),
		s.TextColor(fg),
		s.Shrink(0),
	).Children(func() {
		if iconName != "" {
			ui.Icon(icons.Line(iconName)).Style(s.Size(13))
		}
		if text != "" {
			ui.Text(text).Style(
				s.FontSize(11.5),
				s.FontWeight(s.Medium),
				s.NoWrap(true),
				theme.Tabular(),
			)
		}
	})
}

// NumericText renders a rolling tabular numeral text (ContentTransition{Numeric: true} + tnum).
func NumericText(value func() string, attrs ...s.Attr) ui.Element {
	el := ui.Text(value).
		Style(theme.NumericStyle()).
		ContentTransition(ui.ContentTransition{
			Numeric:   true,
			Animation: motion.SpringSegment,
		})
	if len(attrs) > 0 {
		el.Style(attrs...)
	}
	return el
}

// NumericTextStatic renders a static tabular numeral text with tnum enabled.
func NumericTextStatic(value string, attrs ...s.Attr) ui.Element {
	el := ui.Text(value).Style(theme.NumericStyle())
	if len(attrs) > 0 {
		el.Style(attrs...)
	}
	return el
}

// DotBadge renders a crisp circular status dot.
func DotBadge(color s.Color, size float32) ui.Element {
	if size <= 0 {
		size = 7
	}
	return ui.Box().Style(
		s.Size(size),
		s.Shrink(0),
		s.Radius(size/2),
		s.Background(color),
	)
}

// Card renders an opaque depth-2 surface container with concentric LG radius (16 DIP).
func Card(children func()) ui.Element {
	return CardStyled(s.Attr{}, children)
}

// CardStyled renders a Card with additional style attributes merged in.
func CardStyled(extra s.Attr, children func()) ui.Element {
	return ui.Column().
		Style(
			s.Width(s.Fill),
			s.Padding(16),
			s.Gap(theme.GapItem),
			s.Radius(theme.RadiusLG),
			s.Background(theme.C.CardSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.C.CardStroke),
			extra,
		).
		Children(children)
}

// GlassBar renders a Liquid Glass bar container (No.010) for floating overlays/toolbars.
func GlassBar(extra s.Attr, children func()) ui.Element {
	return ui.Row().
		Style(
			s.Align(s.Center),
			s.Gap(theme.GapItem),
			extra,
		).
		Material(glass.Glass{}).
		Children(children)
}

// ScrollEdgeOverlay paints a non-interactive glass.ScrollEdge strip over scrollable content.
func ScrollEdgeOverlay(height float32, bottom, hard bool) ui.Element {
	st := s.Of(
		s.Position(s.Absolute),
		s.Left(0),
		s.Right(0),
		s.Height(height),
	)
	if bottom {
		st = s.Of(st, s.Bottom(0))
	} else {
		st = s.Of(st, s.Top(0))
	}
	return ui.Box().
		Style(st).
		IgnoreInput(true).
		AccessHidden(true).
		Material(glass.ScrollEdge{Bottom: bottom, Hard: hard})
}
