package pages

import (
	"strings"

	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/widgets"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// LoginPage renders the centered, restrained unified authentication screen over AmbientCanvas.
func LoginPage(st *State) {
	if st == nil {
		return
	}

	account := ui.NewSignal(st.StudentID.Peek())
	password := ui.NewSignal("")
	showPassword := ui.NewSignal(false)
	localHint := ui.NewSignal("")

	ui.Watch(account.Get, func(_, _ string) {
		if localHint.Peek() != "" {
			localHint.Set("")
		}
	})
	ui.Watch(password.Get, func(_, _ string) {
		if localHint.Peek() != "" {
			localHint.Set("")
		}
	})

	submit := func() {
		if st.AuthLoading.Peek() {
			return
		}
		acc := strings.TrimSpace(account.Peek())
		pwd := password.Peek()
		if acc == "" {
			localHint.Set("请输入学号")
			return
		}
		if pwd == "" {
			localHint.Set("请输入密码")
			return
		}
		localHint.Set("")
		if st.Actions.OnLogin != nil {
			st.Actions.OnLogin(acc, pwd)
		}
	}

	inputWrapStyle := s.Of(
		s.Width(s.Fill),
		s.Height(44),
		s.Padding(0, 12),
		s.Gap(10),
		s.Align(s.Center),
		s.Radius(theme.RadiusMD),
		s.Background(theme.C.StackSurface1),
		s.BorderWidth(1),
		s.BorderColor(theme.C.Hairline),
		ui.Animate(motion.CardHover()),
	)

	bareInputStyle := s.Of(
		s.Grow(1),
		s.MinWidth(0),
		s.Height(s.Fill),
		s.Padding(0),
		s.Background(s.Transparent),
		s.BorderWidth(0),
		s.FontSize(14),
		s.TextColor(theme.C.TextPrimary),
		s.Shadow([]s.BoxShadow{}),
	)

	widgets.AmbientCanvas(func() {
		ui.Box().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(24),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.MaxWidth(388),
				s.Padding(32, 28, 22, 28),
				s.Gap(16),
				s.Radius(theme.RadiusXL),
				s.Background(theme.C.GlassRow),
				s.BorderWidth(1),
				s.BorderColor(theme.C.CardStroke),
				s.Shadow(
					s.BoxShadow{Y: 2, Blur: 6, Color: theme.C.HairlineSoft},
					s.BoxShadow{Y: 16, Blur: 36, Spread: -10, Color: theme.C.PanelDim},
				),
				s.Enter(s.Opacity(0), s.Y(8)),
				ui.Animate(motion.ModalEnter()),
			).Children(func() {
				// Brand header
				ui.Column().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Gap(10),
					s.MarginBottom(4),
				).Children(func() {
					ui.Image(icons.BrandMark()).Fit(ui.Contain).Style(s.Size(48))
					ui.Text("ScnuJw").Style(
						s.FontSize(22),
						s.FontWeight(s.Semibold),
						s.TextColor(theme.C.TextPrimary),
						s.NoWrap(true),
					)
				})

				// Form fields (学号 + 密码)
				ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Row().Style(inputWrapStyle).Children(func() {
						ui.Icon(icons.Line("user-round")).Style(
							s.Size(16),
							s.Shrink(0),
							s.TextColor(theme.C.TextTertiary),
						)
						ui.TextInput(account).
							OnSubmit(submit).
							Placeholder("学号").
							Label("学号").
							Style(bareInputStyle, theme.Tabular())
					})

					ui.Row().Style(inputWrapStyle).Children(func() {
						ui.Icon(icons.Line("lock")).Style(
							s.Size(16),
							s.Shrink(0),
							s.TextColor(theme.C.TextTertiary),
						)
						ui.TextInput(password).
							Password(func() bool { return !showPassword.Get() }).
							OnSubmit(submit).
							Placeholder("密码").
							Label("密码").
							Style(bareInputStyle)

						toggleBtn := ui.Box().
							Role(ui.RoleButton).
							Focusable().
							Label(func() string {
								if showPassword.Get() {
									return "隐藏密码"
								}
								return "显示密码"
							}).
							Tooltip(func() string {
								if showPassword.Get() {
									return "隐藏密码"
								}
								return "显示密码"
							}).
							OnClick(func() {
								showPassword.Set(!showPassword.Peek())
							}).
							Style(
								s.Size(28),
								s.Shrink(0),
								s.Radius(theme.RadiusSM),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Cursor(s.CursorPointer),
								s.TextColor(theme.C.TextTertiary),
								s.Hover(s.Background(theme.C.GlassControl), s.TextColor(theme.C.TextPrimary)),
								ui.Animate(motion.ButtonTransition()),
							)
						toggleBtn.Children(func() {
							ui.Show(showPassword.Get, func() {
								ui.Icon(icons.Line("eye-off")).Style(s.Size(16))
							}, func() {
								ui.Icon(icons.Line("eye")).Style(s.Size(16))
							})
						})
					})
				})

				// Primary tactile login button (width-locked spinner)
				widgets.Button("登录", widgets.ButtonOptions{
					Variant:   widgets.VariantPrimary,
					Size:      widgets.SizeMD,
					Label:     "登录",
					FullWidth: true,
					Loading:   st.AuthLoading.Get,
				}, submit)

				// Fixed-height feedback line so validation/auth errors never jump layout.
				ui.Box().Style(
					s.Width(s.Fill),
					s.MinHeight(28),
					s.Align(s.Center),
					s.Justify(s.Center),
				).Children(func() {
					msg := func() string {
						if h := localHint.Get(); h != "" {
							return h
						}
						return st.AuthError.Get()
					}
					ui.Show(func() bool { return msg() != "" }, func() {
						ui.Row().Style(
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Gap(6),
							s.MaxWidth(s.Percent(100)),
							s.Enter(s.Opacity(0), s.Y(2)),
							ui.Animate(motion.CardHover()),
						).Children(func() {
							ui.Icon(icons.Line("triangle-alert")).Style(
								s.Size(14),
								s.Shrink(0),
								s.TextColor(theme.C.Danger),
							)
							ui.Text(msg).Style(
								s.FontSize(12.5),
								s.TextColor(theme.C.Danger),
								s.MaxLines(2),
								s.Ellipsis("…"),
								s.TextAlign(s.Center),
							)
						})
					})
				})
			})
		})
	})
}
