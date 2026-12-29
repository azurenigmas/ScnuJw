package pages

import (
	"fmt"
	"strings"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/widgets"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SettingsPage renders the 1:1 Android Profile + clean Desktop Preferences screen ("我的"):
//   - Header "我的" (22 DIP Bold) + current semester pill
//   - IdentityCard with circular rotate-cw sync button
//   - Conditional AuthBrokenReason Danger alert with "重新登录"
//   - Grouped cards: 外观, 课表, 账号与绑定, 通知, 桌面与同步, 关于
//   - Two-tap 退出登录 with 3-second auto-disarm
func SettingsPage(st *State) {
	if st == nil {
		return
	}

	cur := st.Settings.Peek()
	semesterSheetOpen := ui.NewSignal(false)
	logoutArmed := ui.NewSignal(false)
	logoutGen := 0

	update := func(fn func(*domain.Settings)) {
		if st.Actions.OnUpdateSettings != nil {
			st.Actions.OnUpdateSettings(fn)
			return
		}
		next := st.Settings.Peek()
		fn(&next)
		st.Settings.Set(next)
	}

	// Theme segmented: 0=system, 1=light, 2=dark
	themeModes := []domain.ThemeMode{domain.ThemeSystem, domain.ThemeLight, domain.ThemeDark}
	themeIdx := ui.NewSignal(themeModeIndex(cur.Theme))
	ui.Watch(func() domain.ThemeMode { return st.Settings.Get().Theme }, func(m, _ domain.ThemeMode) {
		if idx := themeModeIndex(m); themeIdx.Peek() != idx {
			themeIdx.Set(idx)
		}
	})
	ui.Watch(themeIdx.Get, func(i, prev int) {
		if i == prev || i < 0 || i >= len(themeModes) {
			return
		}
		m := themeModes[i]
		if st.Settings.Peek().Theme != m {
			update(func(cfg *domain.Settings) { cfg.Theme = m })
		}
	})

	// Window mode segmented: 0=standard, 1=vertical
	winModes := []domain.WindowMode{domain.WindowStandard, domain.WindowVertical}
	winIdx := ui.NewSignal(windowModeIndex(cur.WindowMode))
	ui.Watch(func() domain.WindowMode { return st.Settings.Get().WindowMode }, func(m, _ domain.WindowMode) {
		if idx := windowModeIndex(m); winIdx.Peek() != idx {
			winIdx.Set(idx)
		}
	})
	ui.Watch(winIdx.Get, func(i, prev int) {
		if i == prev || i < 0 || i >= len(winModes) {
			return
		}
		m := winModes[i]
		if st.Settings.Peek().WindowMode != m {
			if st.Actions.OnSetWindowMode != nil {
				st.Actions.OnSetWindowMode(m)
			} else {
				update(func(cfg *domain.Settings) { cfg.WindowMode = m })
			}
		}
	})

	// Sync interval segmented: 0=15m, 1=30m, 2=60m, 3=manual(0)
	syncVals := []int{15, 30, 60, 0}
	syncIdx := ui.NewSignal(syncIntervalIndex(cur.SyncIntervalMin))
	ui.Watch(func() int { return st.Settings.Get().SyncIntervalMin }, func(v, _ int) {
		if idx := syncIntervalIndex(v); syncIdx.Peek() != idx {
			syncIdx.Set(idx)
		}
	})
	ui.Watch(syncIdx.Get, func(i, prev int) {
		if i == prev || i < 0 || i >= len(syncVals) {
			return
		}
		v := syncVals[i]
		if st.Settings.Peek().SyncIntervalMin != v {
			update(func(cfg *domain.Settings) { cfg.SyncIntervalMin = v })
		}
	})

	// Notify style segmented: 0=native, 1=compact
	notifyStyles := []domain.NotifyStyle{domain.NotifyNative, domain.NotifyCompact}
	styleIdx := ui.NewSignal(notifyStyleIndex(cur.NotifyStyle))
	ui.Watch(func() domain.NotifyStyle { return st.Settings.Get().NotifyStyle }, func(ns, _ domain.NotifyStyle) {
		if idx := notifyStyleIndex(ns); styleIdx.Peek() != idx {
			styleIdx.Set(idx)
		}
	})
	ui.Watch(styleIdx.Get, func(i, prev int) {
		if i == prev || i < 0 || i >= len(notifyStyles) {
			return
		}
		ns := notifyStyles[i]
		if st.Settings.Peek().NotifyStyle != ns {
			update(func(cfg *domain.Settings) { cfg.NotifyStyle = ns })
		}
	})

	bindSwitch := func(initial bool, getter func(domain.Settings) bool, setter func(*domain.Settings, bool)) *ui.Signal[bool] {
		sig := ui.NewSignal(initial)
		ui.Watch(func() bool { return getter(st.Settings.Get()) }, func(want, _ bool) {
			if sig.Peek() != want {
				sig.Set(want)
			}
		})
		ui.Watch(sig.Get, func(v, prev bool) {
			if v == prev || getter(st.Settings.Peek()) == v {
				return
			}
			update(func(cfg *domain.Settings) { setter(cfg, v) })
		})
		return sig
	}

	hideFreeDaysSig := bindSwitch(cur.HideFreeDays, func(c domain.Settings) bool { return c.HideFreeDays }, func(c *domain.Settings, v bool) { c.HideFreeDays = v })
	notifyEnabledSig := bindSwitch(cur.NotifyEnabled, func(c domain.Settings) bool { return c.NotifyEnabled }, func(c *domain.Settings, v bool) { c.NotifyEnabled = v })
	notifyGradesSig := bindSwitch(cur.NotifyGrades, func(c domain.Settings) bool { return c.NotifyGrades }, func(c *domain.Settings, v bool) { c.NotifyGrades = v })
	notifyExamsSig := bindSwitch(cur.NotifyExams, func(c domain.Settings) bool { return c.NotifyExams }, func(c *domain.Settings, v bool) { c.NotifyExams = v })
	notifyMoodleSig := bindSwitch(cur.NotifyMoodle, func(c domain.Settings) bool { return c.NotifyMoodle }, func(c *domain.Settings, v bool) { c.NotifyMoodle = v })
	notifyMessagesSig := bindSwitch(cur.NotifyMessages, func(c domain.Settings) bool { return c.NotifyMessages }, func(c *domain.Settings, v bool) { c.NotifyMessages = v })
	classReminderSig := bindSwitch(cur.ClassReminder, func(c domain.Settings) bool { return c.ClassReminder }, func(c *domain.Settings, v bool) { c.ClassReminder = v })
	closeToTraySig := bindSwitch(cur.CloseToTray, func(c domain.Settings) bool { return c.CloseToTray }, func(c *domain.Settings, v bool) { c.CloseToTray = v })
	openAtLoginSig := bindSwitch(cur.OpenAtLogin, func(c domain.Settings) bool { return c.OpenAtLogin }, func(c *domain.Settings, v bool) { c.OpenAtLogin = v })

	openMoodleBinding := func() {
		if st.Actions.OnOpenInspector == nil {
			return
		}
		st.Actions.OnOpenInspector("砺儒云绑定", func() {
			widgets.MoodleBindingPanel(widgets.MoodleBindingOptions{
				Bound: st.MoodleTokenBound.Get,
				Mode: func() string {
					m := st.Settings.Get().MoodleTokenMode
					if m == "" {
						return domain.MoodleModeMobileSync
					}
					return m
				},
				PairingActive:    st.PairingActive.Get,
				PairingQRPng:     st.PairingQRPng.Get,
				PairingExpiresAt: st.PairingExpiresAt.Get,
				PairingStatus:    st.PairingStatus.Get,
				PairingError:     st.PairingError.Get,
				OnModeChange: func(mode string) {
					if st.Actions.OnSetMoodleTokenMode != nil {
						st.Actions.OnSetMoodleTokenMode(mode)
						return
					}
					update(func(cfg *domain.Settings) { cfg.MoodleTokenMode = mode })
				},
				OnStartPairing:  st.Actions.OnStartLanPairing,
				OnStopPairing:   st.Actions.OnStopLanPairing,
				OnSubmitManual:  st.Actions.OnSaveMoodleToken,
				OnFetchDirect:   st.Actions.OnFetchMoodleTokenDirect,
				OnResetExplicit: st.Actions.OnResetMoodleTokenExplicit,
				OnReadClipboard: func() string {
					return strings.TrimSpace(mygo.Clipboard.ReadText())
				},
			})
		})
	}

	notifySubDisabled := func() bool {
		return !st.Settings.Get().NotifyEnabled
	}

	ctx := ui.Current()

	ui.ScrollView().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr {
			if st.CompactVertical.Get() {
				return s.Padding(8, 16, 108, 16)
			}
			return s.Padding(theme.PadPage, theme.PadPage, 36, theme.PadPage)
		}),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(740), s.Gap(18)).Children(func() {
				// Header: "我的" (22 DIP Bold) + semester pill
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Padding(6, 4, 0, 4),
				).Children(func() {
					ui.Text("我的").Style(
						s.FontSize(22),
						s.FontWeight(s.Bold),
						s.TextColor(theme.C.TextPrimary),
						s.NoWrap(true),
					)
					ui.Box().Style(
						s.Padding(5, 10),
						s.Radius(12),
						s.Background(theme.C.GlassControl),
						s.Align(s.Center),
						s.Justify(s.Center),
					).Children(func() {
						ui.Text(func() string {
							if st.Syncing.Get() {
								return "正在同步…"
							}
							term, _, _ := resolveTimetableStartGet(st, time.Now())
							return jwxt.TermShortLabel(term)
						}).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(theme.C.TextSecondary), s.NoWrap(true), theme.Tabular())
					})
				})

				// IdentityCard with circular rotate-cw sync button
				widgets.GlassCard(22, s.Of(s.Padding(18, 20), s.Gap(0)), nil, func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
						ui.Box().Style(
							s.Size(44),
							s.Shrink(0),
							s.Radius(22),
							s.Background(theme.C.GlassControl),
							s.BorderWidth(1),
							s.BorderColor(theme.C.Hairline),
							s.Align(s.Center),
							s.Justify(s.Center),
						).Children(func() {
							ui.Icon(icons.Line("user-round")).Style(s.Size(20), s.TextColor(theme.C.TextPrimary))
						})

						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
							ui.Text(func() string {
								name := strings.TrimSpace(st.StudentName.Get())
								if name != "" {
									return name
								}
								if id := strings.TrimSpace(st.StudentID.Get()); id != "" {
									return id
								}
								return "同学"
							}).Style(
								s.FontSize(20),
								s.FontWeight(s.Bold),
								s.TextColor(theme.C.TextPrimary),
								s.SingleLine(true),
								s.Ellipsis("…"),
							)
							ui.Text(func() string {
								if id := strings.TrimSpace(st.StudentID.Get()); id != "" {
									return id
								}
								return "同步后显示学号"
							}).Style(s.FontSize(12.5), s.TextColor(theme.C.TextSecondary), s.SingleLine(true), s.Ellipsis("…"), theme.Tabular())
						})

						widgets.IconButtonWith(widgets.IconButtonOptions{
							Icon:     "rotate-cw",
							Tooltip:  "立即同步",
							Label:    "立即同步",
							Variant:  widgets.VariantSecondary,
							Size:     widgets.SizeSM,
							Spinning: st.Syncing.Get,
						}, func() {
							if st.Actions.OnSyncAll != nil {
								st.Actions.OnSyncAll()
							}
						})
					})
				})

				// Conditional Danger alert when unified auth is broken
				ui.Show(func() bool { return strings.TrimSpace(st.AuthBrokenReason.Get()) != "" }, func() {
					ui.Row().
						Role(ui.RoleButton).
						Focusable().
						Label("重新登录").
						OnClick(func() {
							if st.Actions.OnLogout != nil {
								st.Actions.OnLogout()
							}
						}).
						Style(
							s.Width(s.Fill),
							s.Padding(14, 16),
							s.Gap(12),
							s.Align(s.Center),
							s.Radius(theme.RadiusLG),
							s.Background(theme.C.Danger.Alpha(0.12)),
							s.BorderWidth(1),
							s.BorderColor(theme.C.Danger.Alpha(0.30)),
							s.Cursor(s.CursorPointer),
						).Children(func() {
						ui.Icon(icons.Line("triangle-alert")).Style(s.Size(18), s.TextColor(theme.C.Danger), s.Shrink(0))
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text("统一认证已失效").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.C.Danger))
							ui.Text(st.AuthBrokenReason.Get).Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary), s.MaxLines(2), s.Ellipsis("…"))
						})
						ui.Text("重新登录").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.C.Danger), s.Shrink(0))
					})
				})

				// Group 1: 外观
				settingsSection("外观", []func(){
					func() {
						settingRow("sun", "主题模式", false, func() {
							widgets.IconSegmented(themeIdx, "主题模式", []widgets.IconTabItem{
								{ID: "system", Icon: "monitor", Label: "系统", Tooltip: "跟随系统", ShowLabel: true},
								{ID: "light", Icon: "sun", Label: "浅色", Tooltip: "浅色", ShowLabel: true},
								{ID: "dark", Icon: "moon", Label: "深色", Tooltip: "深色", ShowLabel: true},
							})
						})
					},
					func() {
						settingRow("layout-sidebar", "窗口形态", true, func() {
							widgets.IconSegmented(winIdx, "窗口形态", []widgets.IconTabItem{
								{ID: "standard", Icon: "monitor", Label: "标准", Tooltip: "标准桌面", ShowLabel: true},
								{ID: "vertical", Icon: "layout-sidebar", Label: "纵向", Tooltip: "纵向紧凑", ShowLabel: true},
							})
						})
					},
				})

				// Group 2: 课表
				settingsSection("课表", []func(){
					func() {
						settingRow("eye-off", "隐藏无课的周末", false, func() {
							ui.Switch(hideFreeDaysSig, "").Label("隐藏无课的周末")
						})
					},
					func() {
						settingActionRow("calendar-days", "开学日期", func() string {
							now := time.Now()
							_, start, _ := resolveTimetableStartGet(st, now)
							return fmt.Sprintf("%s（第 %d 周）", start.Format("2006-01-02"), computeTodayWeek(start, now))
						}, func() s.Color { return theme.C.TextSecondary }, false, func() {
							semesterSheetOpen.Set(true)
						})
					},
					func() {
						settingActionRow("file-down", "导出课表", func() string { return "PDF" }, func() s.Color {
							return theme.C.TextSecondary
						}, true, func() {
							if st.Actions.OnExportSchedulePDF != nil {
								st.Actions.OnExportSchedulePDF()
							}
						})
					},
				})

				// Group 3: 账号与绑定
				settingsSection("账号与绑定", []func(){
					func() {
						settingActionRow("key-round", "砺儒云绑定状态", func() string {
							if st.MoodleTokenBound.Get() {
								return "已绑定"
							}
							return "未绑定"
						}, func() s.Color {
							if st.MoodleTokenBound.Get() {
								return theme.C.TextSecondary
							}
							return theme.C.UrgentAccent
						}, true, openMoodleBinding)
					},
				})

				// Group 4: 通知
				settingsSection("通知", []func(){
					func() {
						settingRow("bell", "通知总开关", false, func() {
							ui.Switch(notifyEnabledSig, "").Label("通知总开关")
						})
					},
					func() {
						settingSwitchRow("chart-column-increasing", "新成绩发布", notifyGradesSig, notifySubDisabled, false)
					},
					func() {
						settingSwitchRow("clipboard-check", "考试安排更新", notifyExamsSig, notifySubDisabled, false)
					},
					func() {
						settingSwitchRow("book-open", "砺儒云作业与公告", notifyMoodleSig, notifySubDisabled, false)
					},
					func() {
						settingSwitchRow("inbox", "调课与停课提醒", notifyMessagesSig, notifySubDisabled, false)
					},
					func() {
						settingSwitchRow("clock", "课前 15 分钟提醒", classReminderSig, notifySubDisabled, false)
					},
					func() {
						settingRow("sliders", "通知样式", true, func() {
							widgets.IconSegmented(styleIdx, "通知样式", []widgets.IconTabItem{
								{ID: "native", Label: "原生", ShowLabel: true},
								{ID: "compact", Label: "简洁", ShowLabel: true},
							})
						})
					},
				})

				// Group 5: 桌面与同步
				settingsSection("桌面与同步", []func(){
					func() {
						settingRow("rotate-cw", "同步间隔", false, func() {
							widgets.IconSegmented(syncIdx, "同步间隔", []widgets.IconTabItem{
								{ID: "15m", Label: "15m", ShowLabel: true},
								{ID: "30m", Label: "30m", ShowLabel: true},
								{ID: "60m", Label: "60m", ShowLabel: true},
								{ID: "manual", Label: "手动", ShowLabel: true},
							})
						})
					},
					func() {
						settingRow("monitor", "关闭窗口最小化到托盘", false, func() {
							ui.Switch(closeToTraySig, "").Label("关闭窗口最小化到托盘")
						})
					},
					func() {
						settingRow("shield-check", "开机自启", true, func() {
							ui.Switch(openAtLoginSig, "").Label("开机自启")
						})
					},
				})

				// Group 6: 关于
				settingsSection("关于", []func(){
					func() {
						settingInfoRow("info", "应用", func() string { return "ScnuJw Desktop" }, false)
					},
					func() {
						settingInfoRow("clock", "上次同步", func() string {
							if txt := strings.TrimSpace(st.LastSyncText.Get()); txt != "" {
								return txt
							}
							return "尚未同步"
						}, true)
					},
				})

				// Two-Tap 退出登录 (3-second auto-disarm, 1:1 Android LogoutRow)
				ui.Box().
					Role(ui.RoleButton).
					Focusable().
					Label(func() string {
						if logoutArmed.Get() {
							return "再次点击确认退出"
						}
						return "退出登录"
					}).
					OnClick(func() {
						if logoutArmed.Peek() {
							logoutGen++
							logoutArmed.Set(false)
							if st.Actions.OnLogout != nil {
								st.Actions.OnLogout()
							}
							return
						}
						logoutGen++
						gen := logoutGen
						logoutArmed.Set(true)
						if ctx != nil {
							ctx.After(3*time.Second, func() {
								if logoutGen == gen {
									logoutArmed.Set(false)
								}
							})
						}
					}).
					Style(
						s.Width(s.Fill),
						s.Height(52),
						s.Radius(theme.RadiusLG),
						s.BorderWidth(1),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						s.Pressed(s.Scale(0.985)),
						s.Dynamic(func() s.Attr {
							if logoutArmed.Get() {
								return s.Of(
									s.Background(theme.C.Danger),
									s.BorderColor(theme.C.Danger),
									s.TextColor(theme.C.OnInk),
								)
							}
							return s.Of(
								s.Background(theme.C.GlassRow),
								s.BorderColor(theme.C.CardStroke),
								s.TextColor(theme.C.Danger),
							)
						}),
						ui.Animate(motion.ButtonTransition()),
					).Children(func() {
					ui.Text(func() string {
						if logoutArmed.Get() {
							return "再次点击确认退出"
						}
						return "退出登录"
					}).Style(s.FontSize(14.5), s.FontWeight(s.Semibold), s.NoWrap(true))
				})
			})
		})
	})

	// Semester Start Date calibrator sheet
	widgets.SemesterStartSheet(widgets.SemesterStartSheetOptions{
		Open: semesterSheetOpen,
		Term: func() domain.Term {
			term, _, _ := resolveTimetableStartGet(st, time.Now())
			return term
		},
		CurrentStart: func() time.Time {
			_, start, _ := resolveTimetableStartGet(st, time.Now())
			return start
		},
		IsCustom: func() bool {
			_, _, custom := resolveTimetableStartGet(st, time.Now())
			return custom
		},
		OnConfirm: func(monday time.Time) {
			term, _, _ := resolveTimetableStartPeek(st, time.Now())
			if st.Actions.OnSetTermStartDate != nil {
				st.Actions.OnSetTermStartDate(term, monday)
				return
			}
			key := jwxt.TermStartStorageKey(term)
			formatted := jwxt.MondayOf(monday).Format("2006-01-02")
			update(func(cfg *domain.Settings) {
				if cfg.TermStartDates == nil {
					cfg.TermStartDates = map[string]string{}
				}
				cfg.TermStartDates[key] = formatted
			})
		},
		OnReset: func() {
			term, _, _ := resolveTimetableStartPeek(st, time.Now())
			if st.Actions.OnResetTermStartDate != nil {
				st.Actions.OnResetTermStartDate(term)
				return
			}
			key := jwxt.TermStartStorageKey(term)
			update(func(cfg *domain.Settings) {
				delete(cfg.TermStartDates, key)
			})
		},
	})
}

func settingsSection(title string, rows []func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(title).Style(
			s.FontSize(12.5),
			s.FontWeight(s.Semibold),
			s.TextColor(theme.C.TextSecondary),
			s.Padding(0, 6),
		)
		ui.Column().Style(
			s.Width(s.Fill),
			s.Radius(theme.RadiusLG),
			s.Background(theme.C.GlassRow),
			s.BorderWidth(1),
			s.BorderColor(theme.C.CardStroke),
			s.Overflow(s.Clip),
		).Children(func() {
			for _, r := range rows {
				r()
			}
		})
	})
}

func settingIconTile(iconName string) {
	ui.Box().Style(
		s.Size(30),
		s.Shrink(0),
		s.Radius(9),
		s.Background(theme.C.GlassControl),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Icon(icons.Line(iconName)).Style(s.Size(15.5), s.TextColor(theme.C.TextPrimary))
	})
}

func settingRow(iconName, label string, last bool, control func()) {
	st := s.Of(
		s.Width(s.Fill),
		s.Height(52),
		s.Align(s.Center),
		s.Gap(12),
		s.Padding(0, 16),
	)
	if !last {
		st = s.Of(st, s.BorderWidth(s.Pad(0, 0, 1, 0)), s.BorderColor(theme.C.HairlineSoft))
	}
	ui.Row().Style(st).Children(func() {
		settingIconTile(iconName)
		ui.Text(label).Style(
			s.FontSize(13.5),
			s.FontWeight(s.Medium),
			s.TextColor(theme.C.TextPrimary),
			s.Grow(1),
			s.MinWidth(0),
			s.SingleLine(true),
			s.Ellipsis("…"),
		)
		ui.Row().Style(s.Align(s.Center), s.Shrink(0)).Children(control)
	})
}

func settingSwitchRow(iconName, label string, sig *ui.Signal[bool], disabled func() bool, last bool) {
	st := s.Of(
		s.Width(s.Fill),
		s.Height(52),
		s.Align(s.Center),
		s.Gap(12),
		s.Padding(0, 16),
		s.Dynamic(func() s.Attr {
			if disabled != nil && disabled() {
				return s.Opacity(0.48)
			}
			return s.Opacity(1)
		}),
	)
	if !last {
		st = s.Of(st, s.BorderWidth(s.Pad(0, 0, 1, 0)), s.BorderColor(theme.C.HairlineSoft))
	}
	ui.Row().Style(st).Children(func() {
		settingIconTile(iconName)
		ui.Text(label).Style(
			s.FontSize(13.5),
			s.FontWeight(s.Medium),
			s.TextColor(theme.C.TextPrimary),
			s.Grow(1),
			s.MinWidth(0),
			s.SingleLine(true),
			s.Ellipsis("…"),
		)
		sw := ui.Switch(sig, "").Label(label)
		if disabled != nil {
			sw.Disabled(disabled)
		}
	})
}

func settingActionRow(iconName, label string, value func() string, valueColor func() s.Color, last bool, onClick func()) {
	st := s.Of(
		s.Width(s.Fill),
		s.Height(52),
		s.Align(s.Center),
		s.Gap(12),
		s.Padding(0, 16),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(theme.C.GlassControl)),
		ui.Animate(motion.CardHover()),
	)
	if !last {
		st = s.Of(st, s.BorderWidth(s.Pad(0, 0, 1, 0)), s.BorderColor(theme.C.HairlineSoft))
	}
	ui.Row().
		Role(ui.RoleButton).
		Focusable().
		Label(label).
		OnClick(onClick).
		Style(st).
		Children(func() {
			settingIconTile(iconName)
			ui.Text(label).Style(
				s.FontSize(13.5),
				s.FontWeight(s.Medium),
				s.TextColor(theme.C.TextPrimary),
				s.Grow(1),
				s.MinWidth(0),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
			if value != nil {
				ui.Text(value).Style(
					s.FontSize(12.5),
					s.FontWeight(s.Medium),
					s.Shrink(0),
					s.NoWrap(true),
					theme.Tabular(),
					s.Dynamic(func() s.Attr {
						if valueColor != nil {
							return s.TextColor(valueColor())
						}
						return s.TextColor(theme.C.TextSecondary)
					}),
				)
			}
			ui.Icon(icons.Line("chevron-right")).Style(s.Size(14), s.TextColor(theme.C.TextTertiary), s.Shrink(0))
		})
}

func settingInfoRow(iconName, label string, value func() string, last bool) {
	st := s.Of(
		s.Width(s.Fill),
		s.Height(52),
		s.Align(s.Center),
		s.Gap(12),
		s.Padding(0, 16),
	)
	if !last {
		st = s.Of(st, s.BorderWidth(s.Pad(0, 0, 1, 0)), s.BorderColor(theme.C.HairlineSoft))
	}
	ui.Row().Style(st).Children(func() {
		settingIconTile(iconName)
		ui.Text(label).Style(
			s.FontSize(13.5),
			s.FontWeight(s.Medium),
			s.TextColor(theme.C.TextPrimary),
			s.Grow(1),
			s.MinWidth(0),
			s.SingleLine(true),
			s.Ellipsis("…"),
		)
		ui.Text(value).Style(
			s.FontSize(12.5),
			s.FontWeight(s.Medium),
			s.TextColor(theme.C.TextSecondary),
			s.Shrink(0),
			s.NoWrap(true),
			theme.Tabular(),
		)
	})
}

func themeModeIndex(m domain.ThemeMode) int {
	switch m {
	case domain.ThemeLight:
		return 1
	case domain.ThemeDark:
		return 2
	default:
		return 0
	}
}

func windowModeIndex(m domain.WindowMode) int {
	if m == domain.WindowVertical {
		return 1
	}
	return 0
}

func syncIntervalIndex(min int) int {
	switch min {
	case 15:
		return 0
	case 30:
		return 1
	case 60:
		return 2
	default:
		return 3
	}
}

func notifyStyleIndex(st domain.NotifyStyle) int {
	if st == domain.NotifyCompact {
		return 1
	}
	return 0
}
