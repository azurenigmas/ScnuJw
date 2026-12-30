package pages

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/widgets"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	timetableSections         = 11
	timetablePortraitSecH     = float32(58)
	timetableDesktopSecH      = float32(60)
	timetableDayHeaderH       = float32(50)
	timetablePortraitRailMinW = float32(26)
	timetablePortraitRailMaxW = float32(66)
	timetableDesktopRailMinW  = float32(28)
	timetableDesktopRailMaxW  = float32(54)
)

var (
	timetableWeekdays      = [7]string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"}
	timetableWeekdaysShort = [7]string{"一", "二", "三", "四", "五", "六", "日"}
)

func resolveTimetableStartGet(st *State, now time.Time) (domain.Term, time.Time, bool) {
	term := st.TimetableTerm.Get()
	if term.XNM == "" || term.XQM == "" {
		term = jwxt.CurrentTerm(now)
	}
	cfg := st.Settings.Get()
	start, custom := jwxt.ResolveTermStart(term, cfg.TermStartDates)
	return term, start, custom
}

func resolveTimetableStartPeek(st *State, now time.Time) (domain.Term, time.Time, bool) {
	term := st.TimetableTerm.Peek()
	if term.XNM == "" || term.XQM == "" {
		term = jwxt.CurrentTerm(now)
	}
	cfg := st.Settings.Peek()
	start, custom := jwxt.ResolveTermStart(term, cfg.TermStartDates)
	return term, start, custom
}

func activeTimetableCoursesGet(st *State) []domain.Course {
	term := st.TimetableTerm.Get()
	cur := jwxt.CurrentTerm(time.Now())
	if term.XNM != "" && term.XQM != "" && term != cur && st.TimetableCourses != nil {
		return st.TimetableCourses.Get()
	}
	return st.Courses.Get()
}

func isCurrentTimetableTermGet(st *State, now time.Time) bool {
	term := st.TimetableTerm.Get()
	if term.XNM == "" || term.XQM == "" {
		return true
	}
	return term == jwxt.CurrentTerm(now)
}

func computeTodayWeek(start, now time.Time) int {
	w := jwxt.WeekOf(start, now)
	if w < 1 {
		return 1
	}
	if w > jwxt.MaxWeek {
		return jwxt.MaxWeek
	}
	return w
}

// TimetablePage renders the Android-parity weekly course timetable grid with:
//   - Portrait 1:1 TimetableTopBar (week odometer, unread inbox bell, frosted stepper capsule)
//   - Desktop clean toolbar (week stepper, hide weekend, semester start date, PDF export)
//   - Collapsible/expandable period rail driven by motion.SpringRail
//   - Sticky 50 DIP weekday header with solid Ink circle for today
//   - 8-tone frosted glass course blocks with true available-width auto-fit typography
//   - Clean tinted Course Detail inspector and SemesterStartSheet calibrator
func TimetablePage(st *State) {
	if st == nil {
		return
	}

	weekPickerOpen := ui.NewSignal(false)
	termPickerOpen := ui.NewSignal(false)
	semesterSheetOpen := ui.NewSignal(false)

	timetableTermKey := ui.NewSignal(jwxt.TermKey(st.TimetableTerm.Peek()))
	ui.Watch(st.TimetableTerm.Get, func(t, _ domain.Term) {
		k := jwxt.TermKey(t)
		if timetableTermKey.Peek() != k {
			timetableTermKey.Set(k)
		}
	})
	ui.Watch(timetableTermKey.Get, func(k, prev string) {
		if k == prev || k == "" {
			return
		}
		for _, t := range st.Terms.Peek() {
			if jwxt.TermKey(t) == k {
				if st.TimetableTerm.Peek() != t {
					st.TimetableTerm.Set(t)
				}
				if st.Actions.OnSelectTimetableTerm != nil {
					st.Actions.OnSelectTimetableTerm(t)
				}
				return
			}
		}
	})

	initialExpanded := !st.CompactVertical.Peek()
	railExpanded := ui.NewSignal(initialExpanded)
	initRailVal := float32(0)
	if initialExpanded {
		initRailVal = 1
	}
	railAnim := ui.NewAnimated(initRailVal, motion.SpringRail)

	ui.Watch(st.CompactVertical.Get, func(compact, prev bool) {
		if compact != prev {
			railExpanded.Set(!compact)
		}
	})
	ui.Watch(railExpanded.Get, func(exp, _ bool) {
		if exp {
			railAnim.Set(1)
		} else {
			railAnim.Set(0)
		}
	})

	delayedLoading := widgets.DelayedFlag(func() bool {
		loading := st.Syncing.Get() || (st.TimetableLoading != nil && st.TimetableLoading.Get())
		return loading && len(activeTimetableCoursesGet(st)) == 0
	}, 300*time.Millisecond, 500*time.Millisecond)

	jumpTodayWeek := func() {
		now := time.Now()
		_, start, _ := resolveTimetableStartPeek(st, now)
		st.CurrentWeek.Set(computeTodayWeek(start, now))
	}

	stepWeek := func(delta int) {
		next := st.CurrentWeek.Peek() + delta
		if next < 1 {
			next = 1
		}
		if next > jwxt.MaxWeek {
			next = jwxt.MaxWeek
		}
		st.CurrentWeek.Set(next)
	}

	toggleHideFreeDays := func() {
		want := !st.Settings.Peek().HideFreeDays
		if st.Actions.OnUpdateSettings != nil {
			st.Actions.OnUpdateSettings(func(cfg *domain.Settings) {
				cfg.HideFreeDays = want
			})
		} else {
			cfg := st.Settings.Peek()
			cfg.HideFreeDays = want
			st.Settings.Set(cfg)
		}
	}

	openInbox := func() {
		st.ToolsTab.Set(3)
		if st.CompactVertical.Peek() {
			st.HubSubPage.Set("inbox")
		}
		if st.Actions.OnNavigate != nil {
			st.Actions.OnNavigate(domain.RouteTools)
		} else {
			st.Route.Set(domain.RouteTools)
		}
	}

	todayWeekGet := func() int {
		now := time.Now()
		if !isCurrentTimetableTermGet(st, now) {
			return 1
		}
		_, start, _ := resolveTimetableStartGet(st, now)
		return computeTodayWeek(start, now)
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr {
			if st.CompactVertical.Get() {
				return s.Padding(4, 8, 0, 8)
			}
			return s.Padding(theme.PadPage-4, theme.PadPage, 0, theme.PadPage)
		}),
		s.Gap(6),
	).Children(func() {
		// Top header: Portrait Android 1:1 TimetableTopBar vs Desktop Toolbar
		ui.Show(st.CompactVertical.Get, func() {
			timetablePortraitTopBar(st, todayWeekGet, stepWeek, jumpTodayWeek, func() {
				weekPickerOpen.Set(true)
			}, func() {
				termPickerOpen.Set(true)
			}, openInbox)
		}, func() {
			timetableDesktopToolbar(st, timetableTermKey, todayWeekGet, stepWeek, jumpTodayWeek, func() {
				weekPickerOpen.Set(true)
			}, toggleHideFreeDays, func() {
				semesterSheetOpen.Set(true)
			})
		})

		// Body: Skeleton / Empty / Weekly Grid
		ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Show(delayedLoading.Get, func() {
				timetableSkeleton()
			}, func() {
				ui.Show(func() bool {
					return len(coursesInWeek(activeTimetableCoursesGet(st), st.CurrentWeek.Get())) == 0
				}, func() {
					ui.Dynamic(func() {
						all := activeTimetableCoursesGet(st)
						curW := st.CurrentWeek.Get()
						now := time.Now()
						term, _, _ := resolveTimetableStartGet(st, now)
						isCurTerm := term == jwxt.CurrentTerm(now)
						errMsg := ""
						if st.TimetableError != nil {
							errMsg = st.TimetableError.Get()
						}
						if len(all) == 0 {
							title := "暂无课表数据"
							desc := "点击刷新按钮从教务系统同步本学期课表。"
							btnLabel := "立即同步"
							onRetry := func() {
								if st.Actions.OnSyncAll != nil {
									st.Actions.OnSyncAll()
								}
							}
							if !isCurTerm {
								title = jwxt.TermShortLabel(term) + " 暂无课表"
								desc = "教务系统可能尚未开放该学期排课，可点击刷新重试。"
								btnLabel = "刷新该学期"
								tCopy := term
								onRetry = func() {
									if st.Actions.OnRefreshTimetableTerm != nil {
										st.Actions.OnRefreshTimetableTerm(tCopy)
									} else if st.Actions.OnSelectTimetableTerm != nil {
										st.Actions.OnSelectTimetableTerm(tCopy)
									}
								}
							}
							if errMsg != "" {
								desc = errMsg
							}
							widgets.EmptyState(
								widgets.EmptyPage,
								"calendar-x",
								title,
								desc,
								widgets.EmptyAction{
									Label:   btnLabel,
									Primary: true,
									OnClick: onRetry,
								},
							)
							return
						}
						firstWeek := firstScheduledWeek(all)
						actions := []widgets.EmptyAction{
							{Label: "调整开学日期", OnClick: func() { semesterSheetOpen.Set(true) }},
						}
						if firstWeek > 0 && firstWeek != curW {
							w := firstWeek
							actions = append(actions, widgets.EmptyAction{
								Label:   fmt.Sprintf("查看第 %d 周", w),
								Primary: true,
								OnClick: func() { st.CurrentWeek.Set(w) },
							})
						}
						widgets.EmptyState(
							widgets.EmptyPage,
							"calendar-x",
							fmt.Sprintf("第 %d 周暂无课程", curW),
							"可切换周次或调整本学期开学日期。",
							actions...,
						)
					})
				}, func() {
					timetableGrid(st, railExpanded, railAnim)
				})
			})
		})
	})

	// Week Picker sheet (1..20 / 1..30, no week calibration button)
	ui.Show(weekPickerOpen.Get, func() {
		weekPickerOverlay(st, weekPickerOpen, semesterSheetOpen)
	})

	// Term Picker sheet (portrait subtitle click)
	ui.Show(termPickerOpen.Get, func() {
		timetableTermPickerOverlay(st, termPickerOpen)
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
			if st.Actions.OnUpdateSettings != nil {
				st.Actions.OnUpdateSettings(func(cfg *domain.Settings) {
					if cfg.TermStartDates == nil {
						cfg.TermStartDates = map[string]string{}
					}
					cfg.TermStartDates[key] = formatted
				})
			} else {
				cfg := st.Settings.Peek()
				if cfg.TermStartDates == nil {
					cfg.TermStartDates = map[string]string{}
				}
				cfg.TermStartDates[key] = formatted
				st.Settings.Set(cfg)
			}
		},
		OnReset: func() {
			term, _, _ := resolveTimetableStartPeek(st, time.Now())
			if st.Actions.OnResetTermStartDate != nil {
				st.Actions.OnResetTermStartDate(term)
				return
			}
			key := jwxt.TermStartStorageKey(term)
			if st.Actions.OnUpdateSettings != nil {
				st.Actions.OnUpdateSettings(func(cfg *domain.Settings) {
					delete(cfg.TermStartDates, key)
				})
			} else {
				cfg := st.Settings.Peek()
				delete(cfg.TermStartDates, key)
				st.Settings.Set(cfg)
			}
		},
	})
}

func timetablePortraitTopBar(
	st *State,
	todayWeekGet func() int,
	stepWeek func(int),
	jumpTodayWeek func(),
	openWeekPicker func(),
	openTermPicker func(),
	openInbox func(),
) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(6, 4, 4, 8),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(8),
		s.Shrink(0),
	).Children(func() {
		// Left: 第 X 周 ▾ + subtitle
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Row().
				Role(ui.RoleButton).
				Focusable().
				Label("选择周次").
				Tooltip("选择周次").
				OnClick(openWeekPicker).
				Style(
					s.Align(s.Center),
					s.Gap(3),
					s.Cursor(s.CursorPointer),
					s.Pressed(s.Scale(0.96)),
					ui.Animate(motion.CardHover()),
				).Children(func() {
				ui.Text("第").Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(theme.C.TextPrimary), s.NoWrap(true))
				widgets.NumericText(func() string {
					return fmt.Sprintf("%d", st.CurrentWeek.Get())
				}, s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(theme.C.TextPrimary))
				ui.Text("周").Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(theme.C.TextPrimary), s.NoWrap(true))
				ui.Icon(icons.Line("chevron-down")).Style(s.Size(13), s.TextColor(theme.C.TextSecondary))

				ui.Show(func() bool { return st.CurrentWeek.Get() != todayWeekGet() }, func() {
					ui.Box().Style(
						s.MarginLeft(4),
						s.Padding(2, 6),
						s.Radius(6),
						s.Background(theme.C.GlassControl),
						s.Align(s.Center),
						s.Justify(s.Center),
					).Children(func() {
						ui.Text(func() string {
							if st.CurrentWeek.Get() < todayWeekGet() {
								return "已过"
							}
							return "未来"
						}).Style(s.FontSize(10.5), s.FontWeight(s.Medium), s.TextColor(theme.C.TextSecondary), s.NoWrap(true))
					})
				})
			})

			ui.Row().
				Role(ui.RoleButton).
				Focusable().
				Label("切换课表学期").
				Tooltip("切换学期").
				OnClick(openTermPicker).
				Style(
					s.Align(s.Center),
					s.Gap(3),
					s.Cursor(s.CursorPointer),
					s.Pressed(s.Scale(0.96)),
					ui.Animate(motion.CardHover()),
				).Children(func() {
				ui.Text(func() string {
					now := time.Now()
					term, start, _ := resolveTimetableStartGet(st, now)
					label := jwxt.TermShortLabel(term)
					if days := jwxt.DaysUntilStart(start, now); days > 0 {
						return fmt.Sprintf("%s · 距开学 %d 天", label, days)
					}
					return label
				}).Style(
					s.FontSize(12),
					s.SingleLine(true),
					s.Ellipsis("…"),
					theme.Tabular(),
					s.Dynamic(func() s.Attr {
						if isCurrentTimetableTermGet(st, time.Now()) {
							return s.TextColor(theme.C.TextTertiary)
						}
						return s.Of(s.TextColor(theme.C.TextPrimary), s.FontWeight(s.Medium))
					}),
				)
				ui.Icon(icons.Line("chevron-down")).Style(s.Size(10.5), s.TextColor(theme.C.TextTertiary), s.Shrink(0))
			})
		})

		// Right: circular bell + frosted stepper capsule
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Shrink(0)).Children(func() {
			// Unread inbox bell
			ui.Box().
				Role(ui.RoleButton).
				Focusable().
				Label("收件箱").
				Tooltip("收件箱").
				OnClick(openInbox).
				Style(
					s.Size(34),
					s.Radius(17),
					s.Background(theme.C.GlassRow),
					s.BorderWidth(1),
					s.BorderColor(theme.C.Hairline),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(theme.C.CardSurface)),
					s.Pressed(s.Scale(0.90)),
					ui.Animate(motion.ButtonTransition()),
				).Children(func() {
				ui.Icon(icons.Line("bell")).Style(s.Size(16), s.TextColor(theme.C.TextPrimary))
				ui.Show(func() bool { return st.UnreadCount.Get() > 0 }, func() {
					ui.Box().
						IgnoreInput(true).
						Style(
							s.Position(s.Absolute),
							s.Top(6),
							s.Right(6),
							s.Size(6),
							s.Radius(3),
							s.Background(theme.C.UrgentAccent),
						)
				})
			})

			// Frosted stepper capsule: [ < | 本周(when != todayWeek) | > ]
			ui.Row().Style(
				s.Height(34),
				s.Padding(0, 2),
				s.Gap(1),
				s.Align(s.Center),
				s.Radius(17),
				s.Background(theme.C.GlassRow),
				s.BorderWidth(1),
				s.BorderColor(theme.C.Hairline),
				s.Shrink(0),
			).Children(func() {
				capsuleChevronButton("chevron-left", "上一周", func() bool {
					return st.CurrentWeek.Get() <= 1
				}, func() { stepWeek(-1) })

				ui.Show(func() bool { return st.CurrentWeek.Get() != todayWeekGet() }, func() {
					ui.Box().
						Role(ui.RoleButton).
						Focusable().
						Label("回到本周").
						Tooltip("回到本周").
						OnClick(jumpTodayWeek).
						Style(
							s.Height(26),
							s.Padding(0, 8),
							s.Radius(13),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(theme.C.GlassControl)),
							s.Pressed(s.Scale(0.94)),
							ui.Animate(motion.ButtonTransition()),
						).Children(func() {
						ui.Text("本周").Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary), s.NoWrap(true))
					})
				})

				capsuleChevronButton("chevron-right", "下一周", func() bool {
					return st.CurrentWeek.Get() >= jwxt.MaxWeek
				}, func() { stepWeek(1) })
			})
		})
	})
}

func capsuleChevronButton(iconName, tip string, disabled func() bool, onClick func()) {
	ui.Box().
		Role(ui.RoleButton).
		Focusable().
		Label(tip).
		Tooltip(tip).
		Disabled(disabled).
		OnClick(func() {
			if disabled == nil || !disabled() {
				onClick()
			}
		}).
		Style(
			s.Size(30),
			s.Radius(15),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.TextColor(theme.C.TextPrimary),
			s.Hover(s.Background(theme.C.GlassControl)),
			s.Pressed(s.Scale(0.86)),
			s.Disabled(s.Opacity(0.28), s.Cursor(s.CursorDefault)),
			ui.Animate(motion.ButtonTransition()),
		).Children(func() {
		ui.Icon(icons.Line(iconName)).Style(s.Size(15))
	})
}

func timetableDesktopToolbar(
	st *State,
	termKey *ui.Signal[string],
	todayWeekGet func() int,
	stepWeek func(int),
	jumpTodayWeek func(),
	openWeekPicker func(),
	toggleHideFreeDays func(),
	openSemesterSheet func(),
) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(8),
		s.Shrink(0),
	).Children(func() {
		// Left: [ < 第 X 周 ▾ > ] [本周 (when != todayWeek)]
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Shrink(0)).Children(func() {
			ui.Row().Style(
				s.Align(s.Center),
				s.Gap(1),
				s.Padding(2),
				s.Radius(theme.RadiusMD),
				s.Background(theme.C.GlassRow),
				s.BorderWidth(1),
				s.BorderColor(theme.C.Hairline),
				s.Shrink(0),
			).Children(func() {
				widgets.IconButtonWith(widgets.IconButtonOptions{
					Icon:     "chevron-left",
					Tooltip:  "上一周",
					Label:    "上一周",
					Variant:  widgets.VariantGhost,
					Size:     widgets.SizeSM,
					Disabled: func() bool { return st.CurrentWeek.Get() <= 1 },
				}, func() { stepWeek(-1) })

				ui.Row().
					Role(ui.RoleButton).
					Focusable().
					Label("选择周次").
					Tooltip("点击选择周次").
					OnClick(openWeekPicker).
					Style(
						s.Height(28),
						s.Padding(0, 8),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Gap(3),
						s.Radius(theme.RadiusSM),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.C.GlassControl)),
					).Children(func() {
					ui.Text("第").Style(s.FontSize(12.5), s.TextColor(theme.C.TextSecondary), s.NoWrap(true))
					widgets.NumericText(func() string {
						return fmt.Sprintf("%d", st.CurrentWeek.Get())
					}, s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary), s.TextAlign(s.Center))
					ui.Text("周").Style(s.FontSize(12.5), s.TextColor(theme.C.TextSecondary), s.NoWrap(true))
					ui.Icon(icons.Line("chevron-down")).Style(s.Size(12), s.TextColor(theme.C.TextTertiary))
				})

				widgets.IconButtonWith(widgets.IconButtonOptions{
					Icon:     "chevron-right",
					Tooltip:  "下一周",
					Label:    "下一周",
					Variant:  widgets.VariantGhost,
					Size:     widgets.SizeSM,
					Disabled: func() bool { return st.CurrentWeek.Get() >= jwxt.MaxWeek },
				}, func() { stepWeek(1) })
			})

			ui.Show(func() bool { return st.CurrentWeek.Get() != todayWeekGet() }, func() {
				ui.Box().
					Role(ui.RoleButton).
					Focusable().
					Label("回到本周").
					Tooltip("回到本周").
					OnClick(jumpTodayWeek).
					Style(
						s.Height(30),
						s.Padding(0, 10),
						s.Radius(theme.RadiusSM),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Cursor(s.CursorPointer),
						s.Background(theme.C.Ink),
						s.TextColor(theme.C.OnInk),
						s.Pressed(s.Scale(0.96)),
						ui.Animate(motion.ButtonTransition()),
					).Children(func() {
					ui.Text("本周").Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
				})
			})

			ui.Show(func() bool { return len(st.Terms.Get()) > 0 }, func() {
				termOptions := func() []string {
					terms := st.Terms.Get()
					keys := make([]string, 0, len(terms))
					for _, t := range terms {
						keys = append(keys, jwxt.TermKey(t))
					}
					return keys
				}
				termLabel := func(key string) string {
					for _, t := range st.Terms.Peek() {
						if jwxt.TermKey(t) == key {
							return jwxt.TermShortLabel(t)
						}
					}
					if cur := st.TimetableTerm.Peek(); cur.XNM != "" {
						return jwxt.TermShortLabel(cur)
					}
					return "选择学期"
				}
				ui.SelectNamed(termKey, termOptions, termLabel).
					Label("课表学期").
					Style(
						s.Height(32),
						s.FontSize(12.5),
						s.Radius(theme.RadiusSM),
						s.Background(theme.C.GlassRow),
						s.BorderColor(theme.C.Hairline),
						theme.Tabular(),
					)
			})
		})

		// Right: icon-only [隐藏无课周末] [开学日期] [导出 PDF]
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Shrink(0)).Children(func() {
			ui.Box().
				Role(ui.RoleButton).
				Focusable().
				Label("隐藏无课周末").
				Tooltip(func() string {
					if st.Settings.Get().HideFreeDays {
						return "已隐藏无课的周末，点击显示 7 天"
					}
					return "隐藏无课的周末"
				}).
				OnClick(toggleHideFreeDays).
				Style(
					s.Size(32),
					s.Radius(theme.RadiusSM),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Cursor(s.CursorPointer),
					s.Dynamic(func() s.Attr {
						if st.Settings.Get().HideFreeDays {
							return s.Of(
								s.Background(theme.C.Ink),
								s.TextColor(theme.C.OnInk),
							)
						}
						return s.Of(
							s.Background(s.Transparent),
							s.TextColor(theme.C.TextSecondary),
							s.Hover(s.Background(theme.C.GlassControl), s.TextColor(theme.C.TextPrimary)),
						)
					}),
					ui.Animate(motion.ButtonTransition()),
				).Children(func() {
				ui.Icon(func() *ui.SVG {
					if st.Settings.Get().HideFreeDays {
						return icons.Line("eye-off")
					}
					return icons.Line("eye")
				}).Style(s.Size(16))
			})

			widgets.IconButton("calendar-days", "开学日期", openSemesterSheet)

			widgets.IconButton("file-down", "导出 PDF 课表", func() {
				if st.Actions.OnExportSchedulePDF != nil {
					st.Actions.OnExportSchedulePDF()
				}
			})
		})
	})
}

func weekPickerOverlay(st *State, open *ui.Signal[bool], semesterSheetOpen *ui.Signal[bool]) {
	ui.Overlay(func() {
		ui.Box().
			Style(
				s.Position(s.Absolute),
				s.Top(0),
				s.Right(0),
				s.Bottom(0),
				s.Left(0),
				s.Background(theme.C.PanelDim),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Padding(16),
			).
			Children(func() {
				ui.Column().
					Role(ui.RoleDialog).
					Label("选择周次").
					OnPressOutside(func() { open.Set(false) }).
					OverlayShortcut(0, ui.KeyEscape, func() { open.Set(false) }).
					Style(
						s.Width(332),
						s.MaxWidth(s.Percent(96)),
						s.Padding(18),
						s.Gap(14),
						s.Radius(theme.RadiusLG),
						s.Background(theme.C.CardSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.C.CardStroke),
						s.Shadow(s.BoxShadow{Y: 16, Blur: 40, Color: theme.C.PanelDim}),
					).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("选择周次").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
						widgets.IconButton("x", "关闭", func() { open.Set(false) })
					})

					ui.Dynamic(func() {
						now := time.Now()
						_, start, _ := resolveTimetableStartGet(st, now)
						todayW := computeTodayWeek(start, now)
						allCourses := activeTimetableCoursesGet(st)
						curW := st.CurrentWeek.Get()

						totalWeeks := 20
						if todayW > 20 || maxScheduledWeek(allCourses) > 20 {
							totalWeeks = jwxt.MaxWeek
						}
						rows := (totalWeeks + 4) / 5

						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							for row := 0; row < rows; row++ {
								rIdx := row
								ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
									for col := 0; col < 5; col++ {
										w := rIdx*5 + col + 1
										if w > totalWeeks {
											ui.Box().Style(s.Grow(1), s.MinWidth(0))
											continue
										}
										hasClass := len(coursesInWeek(allCourses, w)) > 0
										isSelected := w == curW
										isToday := w == todayW

										bg := theme.C.StackSurface1
										fg := theme.C.TextPrimary
										bd := s.Transparent
										if isSelected {
											bg = theme.C.Ink
											fg = theme.C.OnInk
										} else if isToday {
											bd = theme.C.Ink
										} else if !hasClass {
											fg = theme.C.TextTertiary
										}

										weekNum := w
										ui.Column().
											Role(ui.RoleButton).
											Focusable().
											Label(fmt.Sprintf("第 %d 周", weekNum)).
											OnClick(func() {
												st.CurrentWeek.Set(weekNum)
												open.Set(false)
											}).
											Style(
												s.Grow(1),
												s.MinWidth(0),
												s.Height(40),
												s.Radius(theme.RadiusSM),
												s.Background(bg),
												s.BorderWidth(1),
												s.BorderColor(bd),
												s.Align(s.Center),
												s.Justify(s.Center),
												s.Gap(2),
												s.Cursor(s.CursorPointer),
												s.Pressed(s.Scale(0.94)),
												ui.Animate(motion.ButtonTransition()),
											).Children(func() {
											widgets.NumericTextStatic(fmt.Sprintf("%d", weekNum), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(fg))
											if hasClass {
												dotCol := theme.C.Success
												if isSelected {
													dotCol = theme.C.OnInk
												}
												widgets.DotBadge(dotCol, 4)
											}
										})
									}
								})
							}
						})

						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
							widgets.Button("开学日期", widgets.ButtonOptions{
								Variant: widgets.VariantGhost,
								Size:    widgets.SizeSM,
								Icon:    "calendar-days",
							}, func() {
								open.Set(false)
								semesterSheetOpen.Set(true)
							})

							widgets.Button("回到本周", widgets.ButtonOptions{
								Variant:  widgets.VariantPrimary,
								Size:     widgets.SizeSM,
								Disabled: func() bool { return st.CurrentWeek.Get() == todayW },
							}, func() {
								st.CurrentWeek.Set(todayW)
								open.Set(false)
							})
						})
					})
				})
			})
	})
}

func timetableTermPickerOverlay(st *State, open *ui.Signal[bool]) {
	ui.Overlay(func() {
		ui.Box().
			Style(
				s.Position(s.Absolute),
				s.Top(0),
				s.Right(0),
				s.Bottom(0),
				s.Left(0),
				s.Background(theme.C.PanelDim),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Padding(16),
			).
			Children(func() {
				ui.Column().
					Role(ui.RoleDialog).
					Label("选择学期").
					OnPressOutside(func() { open.Set(false) }).
					OverlayShortcut(0, ui.KeyEscape, func() { open.Set(false) }).
					Style(
						s.Width(300),
						s.Padding(16),
						s.Gap(10),
						s.Radius(theme.RadiusXL),
						s.Background(theme.C.CardSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.C.CardStroke),
					).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("选择课表学期").Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
						widgets.IconButton("x", "关闭", func() { open.Set(false) })
					})

					ui.Dynamic(func() {
						terms := st.Terms.Get()
						curSelected := st.TimetableTerm.Get()
						nowTerm := jwxt.CurrentTerm(time.Now())
						if curSelected.XNM == "" {
							curSelected = nowTerm
						}
						ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
							for _, term := range terms {
								t := term
								isSelected := t == curSelected
								isCurrent := t == nowTerm
								bg := s.Transparent
								if isSelected {
									bg = theme.C.GlassSelected
								}
								ui.Row().
									Role(ui.RoleButton).
									Focusable().
									Label(jwxt.TermFullLabel(t)).
									OnClick(func() {
										open.Set(false)
										if st.TimetableTerm.Peek() != t {
											st.TimetableTerm.Set(t)
										}
										if st.Actions.OnSelectTimetableTerm != nil {
											st.Actions.OnSelectTimetableTerm(t)
										}
									}).
									Style(
										s.Width(s.Fill),
										s.Height(40),
										s.Padding(0, 12),
										s.Align(s.Center),
										s.Justify(s.SpaceBetween),
										s.Gap(8),
										s.Radius(theme.RadiusSM),
										s.Background(bg),
										s.Cursor(s.CursorPointer),
										s.Hover(s.Background(theme.C.GlassControl)),
									).Children(func() {
									ui.Text(jwxt.TermFullLabel(t)).Style(
										s.FontSize(13),
										s.FontWeight(s.Medium),
										s.TextColor(theme.C.TextPrimary),
										theme.Tabular(),
									)
									if isCurrent {
										widgets.StatusBadge("当前", "", widgets.BadgeInk)
									} else if isSelected {
										ui.Icon(icons.Line("check")).Style(s.Size(14), s.TextColor(theme.C.TextPrimary))
									}
								})
							}
						})
					})
				})
			})
	})
}

func firstScheduledWeek(courses []domain.Course) int {
	for w := 1; w <= jwxt.MaxWeek; w++ {
		for _, c := range courses {
			if jwxt.IncludesWeek(c.WeekMask, w) {
				return w
			}
		}
	}
	return 0
}

func maxScheduledWeek(courses []domain.Course) int {
	best := 0
	for w := jwxt.MaxWeek; w >= 1; w-- {
		for _, c := range courses {
			if jwxt.IncludesWeek(c.WeekMask, w) {
				return w
			}
		}
	}
	return best
}

func timetableSkeleton() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Gap(12),
		s.Padding(8, theme.ScrollbarSafeInset, 24, 0),
	).Children(func() {
		for range 3 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				for range 5 {
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						widgets.SkeletonCard(3)
					})
				}
			})
		}
	})
}

// currentSectionAt returns the 1-based period currently in session, or 0 if between/outside classes.
func currentSectionAt(times []jwxt.SectionTime, now time.Time) int {
	nowMin := now.Hour()*60 + now.Minute()
	for _, st := range times {
		var sh, sm, eh, em int
		if _, err := fmt.Sscanf(st.Start, "%d:%d", &sh, &sm); err != nil {
			continue
		}
		if _, err := fmt.Sscanf(st.End, "%d:%d", &eh, &em); err != nil {
			continue
		}
		if nowMin >= sh*60+sm && nowMin <= eh*60+em {
			return st.Section
		}
	}
	return 0
}

func timetableGrid(st *State, railExpanded *ui.Signal[bool], railAnim *ui.Animated) {
	winSize := ui.Current().Size()

	railWidthFor := func(compact bool, f float32) float32 {
		if compact {
			return timetablePortraitRailMinW + (timetablePortraitRailMaxW-timetablePortraitRailMinW)*f
		}
		return timetableDesktopRailMinW + (timetableDesktopRailMaxW-timetableDesktopRailMinW)*f
	}

	ui.Dynamic(func() {
		compact := st.CompactVertical.Get()
		courses := activeTimetableCoursesGet(st)
		week := st.CurrentWeek.Get()
		cfg := st.Settings.Get()
		now := time.Now()
		todayY, todayM, todayD := now.Date()

		_, termStart, _ := resolveTimetableStartGet(st, now)
		todayW := computeTodayWeek(termStart, now)
		daysUntilStart := jwxt.DaysUntilStart(termStart, now)
		monday := termStart.AddDate(0, 0, (week-1)*7)

		weekCourses := coursesInWeek(courses, week)
		hasWeekend := false
		for _, c := range courses {
			if c.DayOfWeek >= 6 {
				hasWeekend = true
				break
			}
		}
		dayCount := 7
		if cfg.HideFreeDays && !hasWeekend {
			dayCount = 5
		}

		// Deterministic 8-tone assignment across all courses in the term.
		toneKeys := make([]string, 0, len(courses))
		for _, c := range courses {
			toneKeys = append(toneKeys, theme.CourseToneKey(c.Code, c.Name))
		}
		toneMap := theme.CourseToneIndexMap(toneKeys)

		rightInset := theme.ScrollbarSafeInset
		if compact {
			rightInset = 2
		}

		// True available-width calculation accounting for SidebarRailWidth and docked InspectorWidth.
		winW := winSize.Get().Width
		availW := winW
		if compact {
			availW -= 16
		} else {
			availW -= theme.SidebarRailWidth + theme.PadPage*2
			if st.InspectorOpen.Get() && winW >= theme.InspectorBreakpoint {
				availW -= theme.InspectorWidth + 12
			}
		}
		estRailW := timetableDesktopRailMaxW
		if compact {
			estRailW = timetablePortraitRailMinW
		}
		colW := (availW - estRailW - rightInset - float32(dayCount)*4) / float32(dayCount)
		if colW < 36 {
			colW = 36
		}

		secH := timetableDesktopSecH
		if compact {
			secH = timetablePortraitSecH
		}

		times := jwxt.SectionTimesForCourses(courses)
		activeSection := 0
		if week == todayW && daysUntilStart <= 0 {
			activeSection = currentSectionAt(times, now)
		}

		bottomPad := float32(24)
		if compact {
			bottomPad = 104
		}

		railMaxW := timetableDesktopRailMaxW
		if compact {
			railMaxW = timetablePortraitRailMaxW
		}

		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(2)).Children(func() {
			// Sticky 50 DIP weekday header row
			ui.Row().Style(
				s.Width(s.Fill),
				s.Height(timetableDayHeaderH),
				s.Padding(0, rightInset, 0, 0),
				s.Align(s.Center),
				s.Shrink(0),
				s.Gap(4),
			).Children(func() {
				// Clickable month cell toggling period rail expand/collapse
				ui.Column().
					Role(ui.RoleButton).
					Focusable().
					Label("展开或收起节次时间").
					Tooltip("点击展开/收起节次时间").
					OnClick(func() {
						railExpanded.Set(!railExpanded.Peek())
					}).
					Style(
						s.Dynamic(func() s.Attr {
							return s.Width(railWidthFor(compact, railAnim.Get()))
						}),
						s.Height(timetableDayHeaderH),
						s.Shrink(0),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Overflow(s.Clip),
						s.Radius(theme.RadiusSM),
						s.Cursor(s.CursorPointer),
						s.Hover(s.Background(theme.C.GlassControl)),
					).Children(func() {
					widgets.NumericTextStatic(fmt.Sprintf("%d", int(monday.Month())),
						s.FontSize(13),
						s.FontWeight(s.Medium),
						s.TextColor(theme.C.TextPrimary),
					)
					ui.Text("月").Style(s.FontSize(10), s.TextColor(theme.C.TextTertiary), s.NoWrap(true))
				})

				// Day header columns
				for d := 0; d < dayCount; d++ {
					dayDate := monday.AddDate(0, 0, d)
					dy, dm, dd := dayDate.Date()
					isToday := dy == todayY && dm == todayM && dd == todayD
					dayLabel := timetableWeekdays[d]
					if compact {
						dayLabel = timetableWeekdaysShort[d]
					}
					dateText := fmt.Sprintf("%d", dd)
					dateFontSize := float32(13)
					if dd == 1 {
						dateText = fmt.Sprintf("%d月", int(dm))
						dateFontSize = 10
					}

					dayLabelColor := theme.C.TextTertiary
					badgeBG := s.Transparent
					badgeFG := theme.C.TextPrimary
					if isToday {
						dayLabelColor = theme.C.TextPrimary
						badgeBG = theme.C.Ink
						badgeFG = theme.C.OnInk
					}

					ui.Column().Style(
						s.Grow(1),
						s.MinWidth(0),
						s.Height(timetableDayHeaderH),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Gap(3),
					).Children(func() {
						ui.Text(dayLabel).Style(
							s.FontSize(11),
							s.FontWeight(s.Medium),
							s.NoWrap(true),
							s.TextColor(dayLabelColor),
						)
						ui.Box().Style(
							s.Size(26),
							s.Radius(13),
							s.Background(badgeBG),
							s.Align(s.Center),
							s.Justify(s.Center),
						).Children(func() {
							widgets.NumericTextStatic(dateText,
								s.FontSize(dateFontSize),
								s.FontWeight(s.Medium),
								s.TextColor(badgeFG),
							)
						})
					})
				}
			})

			// Scrollable 11-section grid
			ui.ScrollView().Style(
				s.Grow(1),
				s.MinHeight(0),
				s.Width(s.Fill),
				s.Padding(2, rightInset, bottomPad, 0),
			).Children(func() {
				totalH := float32(timetableSections) * secH
				ui.Row().Style(
					s.Width(s.Fill),
					s.Height(totalH),
					s.Align(s.Start),
					s.Gap(4),
				).Children(func() {
					// Collapsible left period rail
					ui.Box().
						Role(ui.RoleButton).
						Focusable().
						Label("节次时间栏").
						Tooltip("点击展开/收起节次时间").
						OnClick(func() {
							railExpanded.Set(!railExpanded.Peek())
						}).
						Style(
							s.Dynamic(func() s.Attr {
								return s.Width(railWidthFor(compact, railAnim.Get()))
							}),
							s.Height(totalH),
							s.Shrink(0),
							s.Radius(12),
							s.Background(theme.C.GlassControl),
							s.Overflow(s.Clip),
							s.Align(s.Center),
							s.Cursor(s.CursorPointer),
						).Children(func() {
						// Inner fixed-width column avoids text re-layout during spring width motion.
						ui.Column().Style(
							s.Width(railMaxW),
							s.Height(totalH),
							s.Align(s.Center),
						).Children(func() {
							for sec := 1; sec <= timetableSections; sec++ {
								period := sec
								isActive := period == activeSection
								pillBG := s.Transparent
								pillFG := theme.C.TextSecondary
								if isActive {
									pillBG = theme.C.Ink
									pillFG = theme.C.OnInk
								}
								ui.Column().Style(
									s.Width(s.Fill),
									s.Height(secH),
									s.Align(s.Center),
									s.Justify(s.Center),
									s.Gap(2),
								).Children(func() {
									ui.Box().Style(
										s.Width(20),
										s.Height(18),
										s.Radius(9),
										s.Background(pillBG),
										s.Align(s.Center),
										s.Justify(s.Center),
									).Children(func() {
										widgets.NumericTextStatic(fmt.Sprintf("%d", period),
											s.FontSize(11),
											s.FontWeight(s.Medium),
											s.TextColor(pillFG),
										)
									})

									ui.Column().Style(
										s.Align(s.Center),
										s.Gap(0),
										s.Dynamic(func() s.Attr {
											f := railAnim.Get()
											alpha := (f - 0.35) / 0.65
											if alpha < 0 {
												alpha = 0
											}
											if alpha > 1 {
												alpha = 1
											}
											return s.Opacity(alpha)
										}),
									).Children(func() {
										widgets.NumericTextStatic(jwxt.SectionStart(times, period), s.FontSize(9.5), s.TextColor(theme.C.TextSecondary))
										widgets.NumericTextStatic(jwxt.SectionEnd(times, period), s.FontSize(9.5), s.TextColor(theme.C.TextTertiary))
									})
								})
							}
						})
					})

					// Day columns area with unified dashed backdrop dividers after periods 4 and 8
					ui.Row().Style(
						s.Grow(1),
						s.MinWidth(0),
						s.Height(totalH),
						s.Gap(4),
					).Draw(func(p *ui.Painter, r ui.Rect) {
						softCol := p.Theme().Resolve(theme.C.HairlineSoft)
						majorCol := p.Theme().Resolve(theme.C.Hairline)
						for sec := 1; sec < timetableSections; sec++ {
							y := r.Y + float32(sec)*secH
							if sec == 4 || sec == 8 {
								var dashPath ui.Path
								dashPath.MoveTo(r.X, y)
								dashPath.LineTo(r.X+r.W, y)
								dashPath.Dash(0, 5, 4)
								p.StrokePath(&dashPath, 1, majorCol)
							} else {
								p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: 1}, softCol, 0)
							}
						}
					}).Children(func() {
						for d := 1; d <= dayCount; d++ {
							dayNum := d
							var dayList []domain.Course
							for _, c := range weekCourses {
								if c.DayOfWeek == dayNum {
									dayList = append(dayList, c)
								}
							}
							ui.Box().Style(
								s.Grow(1),
								s.MinWidth(0),
								s.Height(totalH),
							).Children(func() {
								for _, c := range dayList {
									toneIdx := toneMap[theme.CourseToneKey(c.Code, c.Name)]
									courseBlock(st, c, theme.ToneAt(toneIdx), compact, secH, colW)
								}
							})
						}
					})
				})
			})
		})
	})
}

// estimateTextLines estimates wrapped line count using CJK/ASCII visual width weights.
func estimateTextLines(text string, fontSize, usableW float32) int {
	if text == "" || usableW <= 1 {
		return 0
	}
	var visualW float32
	for _, r := range text {
		if r < 128 {
			visualW += fontSize * 0.58
		} else {
			visualW += fontSize * 1.02
		}
	}
	lines := int((visualW + usableW - 0.1) / usableW)
	if lines < 1 {
		lines = 1
	}
	return lines
}

type tileTextFit struct {
	nameSize     float32
	roomSize     float32
	nameMaxLines int
	roomMaxLines int
}

// fitCourseTileText chooses crisp auto-fitted typography per tile based on true available width & height.
func fitCourseTileText(name, room string, colW, tileH float32, compact bool) tileTextFit {
	padH := float32(6)
	padV := float32(6)
	if compact {
		padH = 3.5
		padV = 5
	}
	usableW := colW - padH*2
	if usableW < 24 {
		usableW = 24
	}
	usableH := tileH - padV*2
	if usableH < 20 {
		usableH = 20
	}

	candidates := [][2]float32{
		{12.0, 10.0},
		{11.5, 9.5},
		{11.0, 9.5},
		{10.5, 9.0},
		{10.0, 9.0},
	}
	const gap = float32(3)

	for _, pair := range candidates {
		ns, rs := pair[0], pair[1]
		nLines := estimateTextLines(name, ns, usableW)
		rLines := estimateTextLines(room, rs, usableW)
		needH := float32(nLines) * ns * 1.24
		if rLines > 0 {
			needH += gap + float32(rLines)*rs*1.18
		}
		if needH <= usableH {
			return tileTextFit{
				nameSize:     ns,
				roomSize:     rs,
				nameMaxLines: nLines + 1,
				roomMaxLines: rLines + 1,
			}
		}
	}

	// Fallback at minimum crisp size with clean ellipsis bounds.
	const minName, minRoom = float32(10.0), float32(9.0)
	roomMax := 0
	roomH := float32(0)
	if room != "" {
		roomMax = 2
		rEst := estimateTextLines(room, minRoom, usableW)
		if rEst < roomMax {
			roomMax = rEst
		}
		roomH = gap + float32(roomMax)*minRoom*1.18
	}
	availNameH := usableH - roomH
	nameMax := int(availNameH / (minName * 1.24))
	if nameMax < 1 {
		nameMax = 1
	}
	return tileTextFit{
		nameSize:     minName,
		roomSize:     minRoom,
		nameMaxLines: nameMax,
		roomMaxLines: roomMax,
	}
}

func courseBlock(st *State, c domain.Course, tone theme.CourseTone, compact bool, secH, colW float32) {
	start := c.StartSection
	if start < 1 {
		start = 1
	}
	if start > timetableSections {
		start = timetableSections
	}
	end := c.EndSection
	if end < start {
		end = start
	}
	if end > timetableSections {
		end = timetableSections
	}

	span := end - start + 1
	top := float32(start-1)*secH + 2
	height := float32(span)*secH - 4

	radius := float32(10)
	padV := float32(6)
	padH := float32(6)
	if compact {
		radius = 12
		padV = 5
		padH = 3.5
	}

	cleanName := jwxt.CleanCourseName(c.Name)
	if cleanName == "" {
		cleanName = strings.TrimSpace(c.Name)
	}
	roomText := shortRoom(c.Room)
	fit := fitCourseTileText(cleanName, roomText, colW, height, compact)

	fg := s.LightDark(tone.LightContent, tone.DarkContent)

	tip := c.Name
	if c.Room != "" {
		tip += " · " + c.Room
	}
	if c.WeeksText != "" {
		tip += " · " + c.WeeksText
	}

	openDetail := func() {
		copyCourse := c
		st.SelectedCourse.Set(&copyCourse)
		if st.Actions.OnOpenInspector != nil {
			times := jwxt.SectionTimesForCourse(copyCourse, jwxt.DefaultSectionTimes())
			st.Actions.OnOpenInspector(cleanName, func() {
				courseInspector(st, copyCourse, tone, times)
			})
		}
	}

	block := ui.Column().
		Role(ui.RoleButton).
		Focusable().
		Label(tip).
		Tooltip(tip).
		OnClick(openDetail).
		ContextMenu(func(m *ui.Menu) {
			m.Item("导出 PDF 课表").OnClick(func() {
				if st.Actions.OnExportSchedulePDF != nil {
					st.Actions.OnExportSchedulePDF()
				}
			})
		}).
		Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Right(0),
			s.Top(top),
			s.Height(height),
			s.Padding(padV, padH),
			s.Justify(s.SpaceBetween),
			s.Gap(2),
			s.Radius(radius),
			s.TextColor(fg),
			s.Overflow(s.Clip),
			s.Cursor(s.CursorPointer),
			s.Pressed(s.Scale(0.96)),
			s.Dynamic(func() s.Attr {
				sel := st.SelectedCourse.Get()
				if sel != nil && sel.ID == c.ID && sel.DayOfWeek == c.DayOfWeek && sel.StartSection == c.StartSection {
					return s.Of(s.BorderWidth(1.5), s.BorderColor(fg))
				}
				return s.Of(s.BorderWidth(0), s.BorderColor(s.Transparent))
			}),
			ui.Animate(motion.ButtonTransition()),
		).
		Draw(func(p *ui.Painter, r ui.Rect) {
			dark := p.Theme().Dark
			pal := theme.Colors(dark)
			white := theme.LightPalette.OnInk

			// Layer 1: Frosted base fill
			p.Fill(r, tone.BaseFor(dark).Alpha(pal.TileGlassAlpha), radius)

			// Layer 2: Vertical tint wash
			fromA, toA := float32(0.10), float32(0.24)
			if dark {
				fromA, toA = 0.14, 0.28
			}
			p.FillGradient(r, ui.LinearGradient{
				Angle: 180,
				From:  tone.Tint.Alpha(fromA),
				To:    tone.Tint.Alpha(toA),
			}, radius)

			// Layer 3: Top specular sheen
			sheenH := r.H * 0.42
			if sheenH > 26 {
				sheenH = 26
			}
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: sheenH}, ui.LinearGradient{
				Angle: 180,
				From:  white.Alpha(pal.TileSheenAlpha),
				To:    s.Transparent,
			}, radius)

			// Layer 4: Crisp 1px glass rim
			rimColor := white.Alpha(pal.TileRimAlpha * 0.65)
			if dark {
				rimColor = tone.Tint.Alpha(0.32)
			}
			p.Border(r, rimColor, 1, radius)
		}).
		Cache()

	block.Children(func() {
		// Top-left: bold course title
		ui.Text(cleanName).Style(
			s.FontSize(fit.nameSize),
			s.FontWeight(s.Bold),
			s.LineHeight(1.22),
			s.TextColor(fg),
			s.MaxLines(fit.nameMaxLines),
			s.Ellipsis("…"),
		)
		// Bottom-left: muted room
		if roomText != "" {
			ui.Text(roomText).Style(
				s.FontSize(fit.roomSize),
				s.LineHeight(1.16),
				s.TextColor(fg),
				s.Opacity(0.78),
				s.MaxLines(fit.roomMaxLines),
				s.Ellipsis("…"),
			)
		}
	})
}

func courseInspector(st *State, c domain.Course, tone theme.CourseTone, times []jwxt.SectionTime) {
	moreOpen := ui.NewSignal(false)

	startStr := jwxt.SectionStart(times, c.StartSection)
	endStr := jwxt.SectionEnd(times, c.EndSection)
	timeRange := ""
	if startStr != "" && endStr != "" {
		timeRange = startStr + " – " + endStr
	}

	sectionLabel := fmt.Sprintf("第 %d–%d 节", c.StartSection, c.EndSection)
	if c.StartSection == c.EndSection {
		sectionLabel = fmt.Sprintf("第 %d 节", c.StartSection)
	}
	if c.DayOfWeek >= 1 && c.DayOfWeek <= 7 {
		sectionLabel = timetableWeekdays[c.DayOfWeek-1] + " · " + sectionLabel
	}

	cleanName := jwxt.CleanCourseName(c.Name)
	if cleanName == "" {
		cleanName = strings.TrimSpace(c.Name)
	}
	fg := s.LightDark(tone.LightContent, tone.DarkContent)

	location := strings.TrimSpace(c.Room)
	if c.Campus != "" {
		if location != "" {
			location += " · " + c.Campus
		} else {
			location = c.Campus
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapGroup), s.Padding(0, 0, 20, 0)).Children(func() {
		// Tinted glass header
		ui.Column().
			Style(
				s.Width(s.Fill),
				s.Padding(16, 18),
				s.Gap(6),
				s.Radius(theme.RadiusLG),
				s.Overflow(s.Clip),
			).
			Draw(func(p *ui.Painter, r ui.Rect) {
				p.FillGradient(r, ui.LinearGradient{
					Angle: 180,
					From:  tone.Tint.Alpha(0.26),
					To:    tone.Tint.Alpha(0.11),
				}, theme.RadiusLG)
				p.Border(r, tone.Tint.Alpha(0.22), 1, theme.RadiusLG)
			}).
			Children(func() {
				widgets.NumericTextStatic(sectionLabel, s.FontSize(12), s.TextColor(fg), s.Opacity(0.76))
				ui.Text(cleanName).Style(
					s.FontSize(18.5),
					s.FontWeight(s.Semibold),
					s.LineHeight(1.3),
					s.TextColor(fg),
				)
				if timeRange != "" {
					widgets.NumericTextStatic(timeRange,
						s.FontSize(20),
						s.FontWeight(s.Medium),
						s.TextColor(fg),
						s.MarginTop(4),
					)
				}
			})

		// Primary rows: 周次 / 教师 / 地点
		ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
			courseDetailRow("周次", c.WeeksText, true, false)
			courseDetailRow("教师", c.Teacher, false, false)
			courseDetailRow("地点", location, false, true)
		})

		// Collapsible "更多信息" (single source of truth for 学分 / 类别 / 考核方式 / 教学班)
		hasMore := strings.TrimSpace(c.Credit) != "" ||
			strings.TrimSpace(c.Category) != "" ||
			strings.TrimSpace(c.ExamMode) != "" ||
			strings.TrimSpace(c.ClassName) != ""
		if hasMore {
			ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
				ui.Row().
					Role(ui.RoleButton).
					Focusable().
					Label("更多信息").
					OnClick(func() { moreOpen.Set(!moreOpen.Peek()) }).
					Style(
						s.Width(s.Fill),
						s.Height(40),
						s.Align(s.Center),
						s.Justify(s.SpaceBetween),
						s.Cursor(s.CursorPointer),
						s.BorderWidth(s.Pad(1, 0, 0, 0)),
						s.BorderColor(theme.C.HairlineSoft),
					).Children(func() {
					ui.Text("更多信息").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.C.TextSecondary))
					ui.Icon(func() *ui.SVG {
						if moreOpen.Get() {
							return icons.Line("chevron-up")
						}
						return icons.Line("chevron-down")
					}).Style(s.Size(14), s.TextColor(theme.C.TextTertiary))
				})

				ui.Show(moreOpen.Get, func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
						if strings.TrimSpace(c.Credit) != "" {
							courseDetailRow("学分", c.Credit, true, false)
						}
						if strings.TrimSpace(c.Category) != "" {
							courseDetailRow("类别", c.Category, false, false)
						}
						if strings.TrimSpace(c.ExamMode) != "" {
							courseDetailRow("考核方式", c.ExamMode, false, false)
						}
						if strings.TrimSpace(c.ClassName) != "" {
							courseDetailRow("教学班", c.ClassName, false, true)
						}
					})
				})
			})
		}

		// Matching pending Moodle assignments for this course
		ui.Dynamic(func() {
			var related []domain.Assignment
			for _, a := range st.Assignments.Get() {
				if !a.Submitted && jwxt.SameCourse(c.Name, a.CourseName) {
					related = append(related, a)
				}
			}
			sort.SliceStable(related, func(i, j int) bool {
				di, dj := related[i].DueDate, related[j].DueDate
				if di <= 0 {
					return false
				}
				if dj <= 0 {
					return true
				}
				return di < dj
			})
			if len(related) > 3 {
				related = related[:3]
			}

			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.MarginTop(4)).Children(func() {
				ui.Text("待交作业").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextTertiary))
				if len(related) == 0 {
					ui.Text("暂无待交作业").Style(s.FontSize(12.5), s.TextColor(theme.C.TextTertiary))
					return
				}
				now := time.Now()
				for _, item := range related {
					a := item
					dueLabel := "无截止"
					isUrgent := false
					if a.DueDate > 0 {
						rem := time.UnixMilli(a.DueDate).Sub(now)
						dueLabel = formatCourseAssignRemaining(rem)
						isUrgent = rem > 0 && rem <= moodleUrgentWindow
					}
					dueColor := theme.C.TextSecondary
					if isUrgent {
						dueColor = theme.C.UrgentAccent
					}
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(10, 12),
						s.Gap(10),
						s.Align(s.Center),
						s.Radius(theme.RadiusMD),
						s.Background(theme.C.StackSurface1),
					).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(a.Name).Style(
								s.FontSize(13),
								s.FontWeight(s.Medium),
								s.TextColor(theme.C.TextPrimary),
								s.SingleLine(true),
								s.Ellipsis("…"),
							)
							if a.DueDate > 0 {
								widgets.NumericTextStatic("截止 "+time.UnixMilli(a.DueDate).Format("01-02 15:04"),
									s.FontSize(11),
									s.TextColor(theme.C.TextMeta),
								)
							}
						})
						widgets.NumericTextStatic(dueLabel, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(dueColor), s.Shrink(0))
					})
				}
			})
		})
	})
}

func courseDetailRow(label, value string, numeric, last bool) {
	val := strings.TrimSpace(value)
	if val == "" {
		val = "—"
	}
	st := s.Of(
		s.Width(s.Fill),
		s.Padding(10, 2),
		s.Align(s.Start),
		s.Gap(12),
	)
	if !last {
		st = s.Of(st, s.BorderWidth(s.Pad(0, 0, 1, 0)), s.BorderColor(theme.C.HairlineSoft))
	}
	ui.Row().Style(st).Children(func() {
		ui.Text(label).Style(s.Width(58), s.Shrink(0), s.FontSize(12.5), s.TextColor(theme.C.TextTertiary))
		if numeric {
			widgets.NumericTextStatic(val, s.Grow(1), s.MinWidth(0), s.FontSize(13.5), s.TextColor(theme.C.TextPrimary))
		} else {
			ui.Text(val).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13.5), s.TextColor(theme.C.TextPrimary))
		}
	})
}

func formatCourseAssignRemaining(d time.Duration) string {
	if d <= 0 {
		return "已截止"
	}
	if d < time.Hour {
		mins := int(d.Minutes())
		if mins < 1 {
			mins = 1
		}
		return fmt.Sprintf("%d 分钟", mins)
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%d 小时", int(d.Hours()))
	}
	return fmt.Sprintf("%d 天", int(d.Hours()/24))
}

func coursesInWeek(courses []domain.Course, week int) []domain.Course {
	if len(courses) == 0 {
		return nil
	}
	out := make([]domain.Course, 0, len(courses))
	for _, c := range courses {
		if jwxt.IncludesWeek(c.WeekMask, week) {
			out = append(out, c)
		}
	}
	return out
}

func shortRoom(room string) string {
	r := strings.TrimSpace(room)
	r = strings.ReplaceAll(r, "校区", "")
	r = strings.ReplaceAll(r, "教学楼", "")
	return strings.TrimSpace(r)
}
