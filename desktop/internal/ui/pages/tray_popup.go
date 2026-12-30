package pages

import (
	"fmt"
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

// TrayPopupView renders the compact native system-tray flyout (312 DIP wide,
// FitContent auto-height). When the host flyout provides Windows 11 Acrylic /
// macOS vibrancy, the window root stays transparent so the system backdrop and
// native rounded frame fill edge-to-edge without any opaque backing box.
func TrayPopupView(st *State) {
	if st == nil {
		return
	}

	c := ui.Current()
	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Background(theme.C.CardSurface)
	}))

	openRoute := func(route domain.Route) {
		if st.Actions.OnNavigate != nil {
			st.Actions.OnNavigate(route)
		}
		if st.Actions.OnShowMainWindow != nil {
			st.Actions.OnShowMainWindow()
		}
	}

	cardStyle := s.Of(
		s.Width(s.Fill),
		s.Padding(10, 12),
		s.Radius(theme.RadiusMD),
		s.Background(theme.C.GlassControl),
		s.BorderWidth(1),
		s.BorderColor(theme.C.HairlineSoft),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(theme.C.GlassSelected)),
		ui.Animate(motion.CardHover()),
	)

	ui.Column().Style(
		s.Width(312),
		s.Padding(12),
		s.Gap(8),
	).Children(func() {
		// Compact status header: brand + live sync timestamp.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Padding(0, 2, 2, 2),
		).Children(func() {
			ui.Text("ScnuJw").Style(
				s.FontSize(12.5),
				s.FontWeight(s.Semibold),
				s.TextColor(theme.C.TextPrimary),
			)
			widgets.NumericText(func() string {
				if st.Syncing.Get() {
					return "正在同步…"
				}
				if ts := st.LastSyncText.Get(); ts != "" {
					return "同步于 " + ts
				}
				return "后台运行中"
			}, s.FontSize(11.5), s.TextColor(theme.C.TextTertiary))
		})

		// Card 1: Next class today (uses TodayWeek, never affected by browsed CurrentWeek).
		ui.Dynamic(func() {
			if st.TrayTick != nil {
				_ = st.TrayTick.Get()
			}
			now := time.Now()
			todayW := st.TodayWeek.Get()
			if todayW <= 0 {
				_, start, _ := resolveTimetableStartGet(st, now)
				todayW = computeTodayWeek(start, now)
			}
			next := findNextClass(st.Courses.Get(), todayW, now)
			if next == nil {
				ui.Row().
					Role(ui.RoleButton).
					Focusable().
					Label("查看课表").
					Style(cardStyle, s.Align(s.Center), s.Gap(8)).
					OnClick(func() { openRoute(domain.RouteTimetable) }).
					Children(func() {
						ui.Icon(icons.Line("calendar-days")).Style(s.Size(15), s.TextColor(theme.C.TextTertiary), s.Shrink(0))
						ui.Text("今日已无后续课程").Style(
							s.FontSize(13),
							s.TextColor(theme.C.TextSecondary),
							s.Grow(1),
							s.MinWidth(0),
						)
						ui.Icon(icons.Line("chevron-right")).Style(s.Size(13), s.TextColor(theme.C.TextTertiary), s.Shrink(0))
					})
				return
			}
			courseCopy := next.course
			ui.Column().
				Role(ui.RoleButton).
				Focusable().
				Label(jwxt.CleanCourseName(next.course.Name)).
				Style(cardStyle, s.Gap(5)).
				OnClick(func() {
					st.SelectedCourse.Set(&courseCopy)
					openRoute(domain.RouteTimetable)
				}).
				Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Icon(icons.Line("calendar-days")).Style(s.Size(14), s.TextColor(theme.C.TextSecondary), s.Shrink(0))
						ui.Text(jwxt.CleanCourseName(next.course.Name)).Style(
							s.FontSize(13.5),
							s.FontWeight(s.Semibold),
							s.TextColor(theme.C.TextPrimary),
							s.Grow(1),
							s.MinWidth(0),
							s.SingleLine(true),
							s.Ellipsis("…"),
						)
						widgets.NumericTextStatic(next.startHM, s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary), s.Shrink(0))
					})
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
						if next.course.Room != "" {
							ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
								ui.Icon(icons.Line("map-pin")).Style(s.Size(12.5), s.TextColor(theme.C.TextTertiary), s.Shrink(0))
								ui.Text(next.course.Room).Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary), s.SingleLine(true), s.Ellipsis("…"))
							})
						} else {
							ui.Spacer()
						}
						ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Shrink(0)).Children(func() {
							ui.Icon(icons.Line("timer")).Style(s.Size(12.5), s.TextColor(theme.C.TextTertiary))
							widgets.NumericTextStatic(formatTrayMinutes(next.minutesLeft), s.FontSize(12), s.TextColor(theme.C.TextSecondary))
						})
					})
				})
		})

		// Card 2: Most urgent unsubmitted assignment DDL.
		ui.Dynamic(func() {
			if st.TrayTick != nil {
				_ = st.TrayTick.Get()
			}
			now := time.Now()
			ddl := findUrgentAssignment(st.Assignments.Get(), now)
			if ddl == nil {
				ui.Row().
					Role(ui.RoleButton).
					Focusable().
					Label("查看作业").
					Style(cardStyle, s.Align(s.Center), s.Gap(8)).
					OnClick(func() { openRoute(domain.RouteMoodle) }).
					Children(func() {
						ui.Icon(icons.Line("circle-check")).Style(s.Size(15), s.TextColor(theme.C.Success), s.Shrink(0))
						ui.Text("暂无待交作业").Style(
							s.FontSize(13),
							s.TextColor(theme.C.TextSecondary),
							s.Grow(1),
							s.MinWidth(0),
						)
						ui.Icon(icons.Line("chevron-right")).Style(s.Size(13), s.TextColor(theme.C.TextTertiary), s.Shrink(0))
					})
				return
			}
			assignCopy := ddl.assign
			ui.Row().
				Role(ui.RoleButton).
				Focusable().
				Label(ddl.assign.Name).
				Style(cardStyle, s.Align(s.Center), s.Gap(8)).
				OnClick(func() {
					st.SelectedAssignment.Set(&assignCopy)
					openRoute(domain.RouteMoodle)
				}).
				Children(func() {
					ui.Icon(icons.Line("flame")).Style(s.Size(15), s.TextColor(theme.C.UrgentAccent), s.Shrink(0))
					ui.Text(ddl.assign.Name).Style(
						s.FontSize(13),
						s.FontWeight(s.Medium),
						s.TextColor(theme.C.TextPrimary),
						s.Grow(1),
						s.MinWidth(0),
						s.SingleLine(true),
						s.Ellipsis("…"),
					)
					widgets.NumericTextStatic(formatTrayDuration(ddl.remaining), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.C.UrgentAccent), s.Shrink(0))
					ui.Icon(icons.Line("chevron-right")).Style(s.Size(13), s.TextColor(theme.C.TextTertiary), s.Shrink(0))
				})
		})

		// Clear 2-action footer: Secondary in-place sync + Primary open main window.
		// Window layout mode (standard / vertical) belongs inside the main window's top bar,
		// avoiding the broken/redundant middle toggle button in the tray flyout.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(2, 0, 0, 0)).Children(func() {
			widgets.Button("立即同步", widgets.ButtonOptions{
				Variant: widgets.VariantSecondary,
				Size:    widgets.SizeSM,
				Icon:    "rotate-cw",
				Label:   "立即同步",
				Loading: st.Syncing.Get,
			}, func() {
				if st.Actions.OnSyncAll != nil {
					st.Actions.OnSyncAll()
				}
			})

			ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				widgets.Button("打开主窗口", widgets.ButtonOptions{
					Variant:   widgets.VariantPrimary,
					Size:      widgets.SizeSM,
					Icon:      "external-link",
					Label:     "打开主窗口",
					FullWidth: true,
				}, func() {
					if st.Actions.OnShowMainWindow != nil {
						st.Actions.OnShowMainWindow()
					}
				})
			})
		})
	})
}

type nextClassInfo struct {
	course      domain.Course
	startHM     string
	minutesLeft int
}

func findNextClass(courses []domain.Course, currentWeek int, now time.Time) *nextClassInfo {
	if len(courses) == 0 {
		return nil
	}
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	table := jwxt.SectionTimesForCourses(courses)
	var best *nextClassInfo
	for _, c := range courses {
		if c.DayOfWeek != weekday {
			continue
		}
		if currentWeek > 0 && c.WeekMask != 0 && !jwxt.IncludesWeek(c.WeekMask, currentWeek) {
			continue
		}
		cTable := jwxt.SectionTimesForCourse(c, table)
		startHM := jwxt.SectionStart(cTable, c.StartSection)
		if startHM == "" {
			continue
		}
		var hh, mm int
		if _, err := fmt.Sscanf(startHM, "%d:%d", &hh, &mm); err != nil {
			continue
		}
		startTime := time.Date(now.Year(), now.Month(), now.Day(), hh, mm, 0, 0, now.Location())
		diff := startTime.Sub(now)
		if diff <= 0 {
			continue
		}
		mins := int(diff.Minutes())
		if diff%time.Minute > 0 {
			mins++
		}
		if best == nil || mins < best.minutesLeft {
			best = &nextClassInfo{course: c, startHM: startHM, minutesLeft: mins}
		}
	}
	return best
}

type urgentDDLInfo struct {
	assign    domain.Assignment
	remaining time.Duration
}

func findUrgentAssignment(assignments []domain.Assignment, now time.Time) *urgentDDLInfo {
	var best *urgentDDLInfo
	for _, a := range assignments {
		if a.Submitted || a.DueDate <= 0 {
			continue
		}
		due := time.UnixMilli(a.DueDate)
		rem := due.Sub(now)
		if rem <= 0 {
			continue
		}
		if best == nil || rem < best.remaining {
			best = &urgentDDLInfo{assign: a, remaining: rem}
		}
	}
	return best
}

func formatTrayMinutes(mins int) string {
	if mins < 60 {
		return fmt.Sprintf("%d 分钟后", max(1, mins))
	}
	h := mins / 60
	m := mins % 60
	if m == 0 {
		return fmt.Sprintf("%d 小时后", h)
	}
	return fmt.Sprintf("%d 小时 %d 分钟后", h, m)
}

func formatTrayDuration(d time.Duration) string {
	if d < time.Hour {
		return fmt.Sprintf("%d 分钟", max(1, int(d.Minutes())))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%d 小时", int(d.Hours()))
	}
	return fmt.Sprintf("%d 天", int(d.Hours()/24))
}
