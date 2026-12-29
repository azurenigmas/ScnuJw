package pages

import (
	"fmt"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/widgets"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TrayPopupView renders the 320 DIP minimal glass popup opened from the system tray.
func TrayPopupView(st *State) {
	if st == nil {
		return
	}

	root := ui.Column().
		Style(
			s.Width(320),
			s.Padding(14),
			s.Gap(10),
			s.Radius(theme.RadiusLG),
			s.BorderWidth(1),
			s.BorderColor(theme.C.Hairline),
		).
		Material(glass.Glass{})

	root.Children(func() {
		// Next class block using TodayWeek (never affected by browsed CurrentWeek).
		ui.Dynamic(func() {
			now := time.Now()
			todayW := st.TodayWeek.Get()
			if todayW <= 0 {
				_, start, _ := resolveTimetableStartGet(st, now)
				todayW = computeTodayWeek(start, now)
			}
			next := findNextClass(st.Courses.Get(), todayW, now)
			if next == nil {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(4, 2)).Children(func() {
					ui.Icon(icons.Line("calendar-days")).Style(s.Size(16), s.TextColor(theme.C.TextTertiary))
					ui.Text("今日已无后续课程").Style(s.FontSize(13), s.TextColor(theme.C.TextSecondary))
				})
				return
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(jwxt.CleanCourseName(next.course.Name)).Style(
						s.FontSize(14),
						s.FontWeight(s.Semibold),
						s.TextColor(theme.C.TextPrimary),
						s.Grow(1),
						s.MinWidth(0),
						s.SingleLine(true),
						s.Ellipsis("…"),
					)
					widgets.NumericTextStatic(next.startHM, s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary))
				})
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
					if next.course.Room != "" {
						ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Icon(icons.Line("map-pin")).Style(s.Size(13), s.TextColor(theme.C.TextTertiary))
							ui.Text(next.course.Room).Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary), s.SingleLine(true), s.Ellipsis("…"))
						})
					} else {
						ui.Spacer()
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
						ui.Icon(icons.Line("timer")).Style(s.Size(13), s.TextColor(theme.C.TextTertiary))
						widgets.NumericTextStatic(formatTrayMinutes(next.minutesLeft), s.FontSize(12), s.TextColor(theme.C.TextSecondary))
					})
				})
			})
		})

		ui.Divider()

		// Most urgent unsubmitted DDL block.
		ui.Dynamic(func() {
			now := time.Now()
			ddl := findUrgentAssignment(st.Assignments.Get(), now)
			if ddl == nil {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(2, 2)).Children(func() {
					ui.Icon(icons.Line("circle-check")).Style(s.Size(15), s.TextColor(theme.C.Success))
					ui.Text("暂无待交作业").Style(s.FontSize(12.5), s.TextColor(theme.C.TextSecondary))
				})
				return
			}
			ui.Row().
				Role(ui.RoleButton).
				Focusable().
				Label(ddl.assign.Name).
				Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Gap(8),
					s.Padding(4, 2),
					s.Radius(theme.RadiusSM),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(theme.C.GlassControl)),
				).
				OnClick(func() {
					st.SelectedAssignment.Set(&ddl.assign)
					if st.Actions.OnNavigate != nil {
						st.Actions.OnNavigate(domain.RouteMoodle)
					}
					if st.Actions.OnShowMainWindow != nil {
						st.Actions.OnShowMainWindow()
					}
				}).
				Children(func() {
					ui.Icon(icons.Line("flame")).Style(s.Size(15), s.TextColor(theme.C.UrgentAccent))
					ui.Text(ddl.assign.Name).Style(
						s.FontSize(12.5),
						s.FontWeight(s.Medium),
						s.TextColor(theme.C.TextPrimary),
						s.Grow(1),
						s.MinWidth(0),
						s.SingleLine(true),
						s.Ellipsis("…"),
					)
					widgets.NumericTextStatic(formatTrayDuration(ddl.remaining), s.FontSize(12), s.TextColor(theme.C.UrgentAccent))
				})
		})

		ui.Divider()

		// Clean 3-action bottom bar: 立即同步, 切换窗口形态, 打开主窗口.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceAround), s.Gap(8)).Children(func() {
			widgets.IconButtonWith(widgets.IconButtonOptions{
				Icon:     "rotate-cw",
				Tooltip:  "立即同步",
				Label:    "立即同步",
				Variant:  widgets.VariantGhost,
				Size:     widgets.SizeSM,
				Spinning: st.Syncing.Get,
			}, func() {
				if st.Actions.OnSyncAll != nil {
					st.Actions.OnSyncAll()
				}
			})

			ui.Dynamic(func() {
				isVertical := st.Settings.Get().WindowMode == domain.WindowVertical
				ico := "layout-sidebar"
				if isVertical {
					ico = "monitor"
				}
				widgets.IconButton(ico, "切换窗口形态", func() {
					if st.Actions.OnToggleWindowMode != nil {
						st.Actions.OnToggleWindowMode()
					}
				})
			})

			widgets.IconButton("external-link", "打开主窗口", func() {
				if st.Actions.OnShowMainWindow != nil {
					st.Actions.OnShowMainWindow()
				}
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
