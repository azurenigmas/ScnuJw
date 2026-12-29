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
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// GradesPage renders grades, exams, and second-class grades strictly filtered by the
// single top-right term selector (aligned 1:1 with Android).
func GradesPage(st *State) {
	termKey := ui.NewSignal(jwxt.TermKey(st.SelectedTerm.Peek()))

	ui.Watch(st.SelectedTerm.Get, func(t, _ domain.Term) {
		k := jwxt.TermKey(t)
		if termKey.Peek() != k {
			termKey.Set(k)
		}
	})

	ui.Watch(termKey.Get, func(k, prev string) {
		if k == prev || k == "" {
			return
		}
		for _, t := range st.Terms.Peek() {
			if jwxt.TermKey(t) == k {
				if st.SelectedTerm.Peek() != t {
					st.SelectedTerm.Set(t)
				}
				if st.Actions.OnSelectTerm != nil {
					st.Actions.OnSelectTerm(t)
				}
				return
			}
		}
	})

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr {
			if st.CompactVertical.Get() {
				return s.Padding(10, 12, 0, 12)
			}
			return s.Padding(theme.PadPage-4, theme.PadPage, 0, theme.PadPage)
		}),
		s.Gap(theme.GapGroup),
	).Children(func() {
		// Top bar: segmented control with crisp labels + single term selector
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(10),
			s.Shrink(0),
		).Children(func() {
			widgets.IconSegmented(st.GradesTab, "成绩与考试", []widgets.IconTabItem{
				{ID: "grades", Icon: "chart-column-increasing", Label: "成绩", Tooltip: "成绩", ShowLabel: true},
				{ID: "exams", Icon: "clipboard-check", Label: "考试", Tooltip: "考试", ShowLabel: true},
				{ID: "second", Icon: "sparkle", Label: "第二类课", Tooltip: "第二类课", ShowLabel: true},
			})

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
						if st.CompactVertical.Peek() {
							return jwxt.TermShortLabel(t)
						}
						return jwxt.TermFullLabel(t)
					}
				}
				if cur := st.SelectedTerm.Peek(); cur.XNM != "" {
					if st.CompactVertical.Peek() {
						return jwxt.TermShortLabel(cur)
					}
					return jwxt.TermFullLabel(cur)
				}
				return "选择学期"
			}

			ui.Show(func() bool { return len(st.Terms.Get()) > 0 }, func() {
				ui.SelectNamed(termKey, termOptions, termLabel).
					Label("学期").
					Style(
						s.Height(34),
						s.FontSize(13),
						s.Radius(theme.RadiusSM),
						s.Background(theme.C.CardSurface),
						s.BorderColor(theme.C.ChipBorder),
						theme.Tabular(),
					)
			}, func() {
				ui.Box().Style(
					s.Height(34),
					s.Padding(0, 12),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Radius(theme.RadiusSM),
					s.Background(theme.C.StackSurface1),
				).Children(func() {
					ui.Text(func() string {
						if cur := st.SelectedTerm.Get(); cur.XNM != "" {
							return jwxt.TermFullLabel(cur)
						}
						return "暂无学期"
					}).Style(s.FontSize(12.5), s.TextColor(theme.C.TextTertiary), theme.Tabular())
				})
			})
		})

		// Active tab view
		ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Show(func() bool { return st.GradesTab.Get() == 0 }, func() {
				gradesListView(st)
			})
			ui.Show(func() bool { return st.GradesTab.Get() == 1 }, func() {
				examsListView(st)
			})
			ui.Show(func() bool { return st.GradesTab.Get() == 2 }, func() {
				secondClassView(st)
			})
		})
	})
}

func gradesListView(st *State) {
	ui.Show(func() bool { return st.TermLoading.Get() && len(st.Grades.Get()) == 0 }, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(4, 0)).Children(func() {
			widgets.SkeletonCard(3)
			widgets.SkeletonCard(4)
		})
	}, func() {
		ui.Show(func() bool { return len(st.Grades.Get()) == 0 }, func() {
			widgets.EmptyState(
				widgets.EmptyPage,
				"chart-column-increasing",
				"本学期暂无成绩",
				"",
				widgets.EmptyAction{
					Label: "刷新该学期",
					OnClick: func() {
						term := st.SelectedTerm.Peek()
						if st.Actions.OnForceRefreshTerm != nil {
							st.Actions.OnForceRefreshTerm(term)
						} else if st.Actions.OnSelectTerm != nil {
							st.Actions.OnSelectTerm(term)
						}
					},
				},
			)
		}, func() {
			calcSummary := func() (gpa, earned float64) {
				grades := st.Grades.Get()
				var weightedSum, gpaCredits float64
				for _, g := range grades {
					if g.Credit > 0 {
						earned += g.Credit
					}
					if g.GPA >= 0 && g.Credit > 0 {
						gpaCredits += g.Credit
						weightedSum += g.GPA * g.Credit
					}
				}
				if gpaCredits > 0 {
					gpa = weightedSum / gpaCredits
				}
				return gpa, earned
			}

			ui.ScrollView().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Padding(0, theme.ScrollbarSafeInset, 24, 0),
			).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapGroup)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
						ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							widgets.CardStyled(s.Of(s.Padding(16, 20), s.Gap(6)), func() {
								ui.Text("加权 GPA").Style(s.FontSize(12), s.TextColor(theme.C.TextTertiary))
								widgets.NumericText(func() string {
									gpa, _ := calcSummary()
									return fmt.Sprintf("%.2f", gpa)
								}, s.FontSize(28), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
							})
						})
						ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							widgets.CardStyled(s.Of(s.Padding(16, 20), s.Gap(6)), func() {
								ui.Text("已修学分").Style(s.FontSize(12), s.TextColor(theme.C.TextTertiary))
								widgets.NumericText(func() string {
									_, earned := calcSummary()
									return fmt.Sprintf("%.1f", earned)
								}, s.FontSize(28), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
							})
						})
					})

					ui.Column().Style(
						s.Width(s.Fill),
						s.Radius(theme.RadiusLG),
						s.Background(theme.C.CardSurface),
						s.BorderWidth(1),
						s.BorderColor(theme.C.CardStroke),
						s.Overflow(s.Clip),
					).Children(func() {
						ui.Row().Style(
							s.Width(s.Fill),
							s.Height(36),
							s.Padding(0, 16),
							s.Gap(12),
							s.Align(s.Center),
							s.Background(theme.C.StackSurface1),
							s.BorderWidth(s.Pad(0, 0, 1, 0)),
							s.BorderColor(theme.C.Hairline),
						).Children(func() {
							ui.Text("课程").Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.C.TextTertiary))
							ui.Show(func() bool { return !st.CompactVertical.Get() }, func() {
								ui.Text("学分").Style(s.Width(52), s.Shrink(0), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.C.TextTertiary), s.TextAlign(s.End))
							})
							ui.Text("成绩").Style(s.Width(64), s.Shrink(0), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.C.TextTertiary), s.TextAlign(s.End))
							ui.Show(func() bool { return !st.CompactVertical.Get() }, func() {
								ui.Text("绩点").Style(s.Width(52), s.Shrink(0), s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.C.TextTertiary), s.TextAlign(s.End))
							})
							ui.Box().Style(s.Width(16), s.Shrink(0))
						})

						ui.For(st.Grades.Get, func(g domain.Grade) string { return g.ID }, func(g domain.Grade) {
							gradeRow(st, g)
						})
					})
				})
			})
		})
	})
}

func gradeRow(st *State, g domain.Grade) {
	cleanName := jwxt.CleanCourseName(g.Name)
	if cleanName == "" {
		cleanName = g.Name
	}
	scoreColor := theme.C.TextPrimary
	if g.ScoreValue > 0 && g.ScoreValue < 60 {
		scoreColor = theme.C.Danger
	}

	openDetail := func() {
		copyGrade := g
		st.SelectedGrade.Set(&copyGrade)
		if st.Actions.OnLoadGradeDetail != nil {
			st.Actions.OnLoadGradeDetail(copyGrade)
		}
		if st.Actions.OnOpenInspector != nil {
			st.Actions.OnOpenInspector(cleanName, func() {
				gradeInspector(st, copyGrade)
			})
		}
	}

	gpaText := "—"
	if g.GPA >= 0 {
		gpaText = fmt.Sprintf("%.2f", g.GPA)
	}

	ui.Row().
		Role(ui.RoleButton).
		Focusable().
		Label(cleanName + " " + g.Score).
		OnClick(openDetail).
		Style(
			s.Width(s.Fill),
			s.MinHeight(48),
			s.Padding(10, 16),
			s.Gap(12),
			s.Align(s.Center),
			s.BorderWidth(s.Pad(0, 0, 1, 0)),
			s.BorderColor(theme.C.HairlineSoft),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.C.StackSurface1)),
			s.Dynamic(func() s.Attr {
				sel := st.SelectedGrade.Get()
				if sel != nil && sel.ID == g.ID {
					return s.Background(theme.C.GlassSelected)
				}
				return s.Background(s.Transparent)
			}),
			ui.Animate(motion.CardHover()),
		).
		Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(cleanName).Tooltip(g.Name).Style(
					s.FontSize(13.5),
					s.FontWeight(s.Medium),
					s.TextColor(theme.C.TextPrimary),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)
				if g.CourseType != "" {
					ui.Text(g.CourseType).Style(s.FontSize(11), s.TextColor(theme.C.TextTertiary), s.SingleLine(true), s.Ellipsis("…"))
				}
			})

			ui.Show(func() bool { return !st.CompactVertical.Get() }, func() {
				widgets.NumericTextStatic(fmt.Sprintf("%.1f", g.Credit),
					s.Width(52), s.Shrink(0), s.FontSize(13), s.TextColor(theme.C.TextSecondary), s.TextAlign(s.End),
				)
			})
			widgets.NumericTextStatic(g.Score,
				s.Width(64), s.Shrink(0), s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(scoreColor), s.TextAlign(s.End),
			)
			ui.Show(func() bool { return !st.CompactVertical.Get() }, func() {
				widgets.NumericTextStatic(gpaText,
					s.Width(52), s.Shrink(0), s.FontSize(13), s.TextColor(theme.C.TextSecondary), s.TextAlign(s.End),
				)
			})
			ui.Icon(icons.Line("chevron-right")).Style(s.Size(15), s.Shrink(0), s.TextColor(theme.C.TextTertiary))
		})
}

func gradeInspector(st *State, g domain.Grade) {
	delayedLoading := widgets.DelayedFlag(st.GradeDetailLoading.Get, 300*time.Millisecond, 500*time.Millisecond)
	gpaStr := "—"
	if g.GPA >= 0 {
		gpaStr = fmt.Sprintf("%.2f", g.GPA)
	}
	scoreColor := theme.C.TextPrimary
	if g.ScoreValue > 0 && g.ScoreValue < 60 {
		scoreColor = theme.C.Danger
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapGroup), s.Padding(4, 0, 16, 0)).Children(func() {
		// Inspector header bar already displays the course name; lead directly with score & metrics.
		widgets.CardStyled(s.Of(s.Padding(14, 16), s.Gap(12), s.Background(theme.C.StackSurface1)), func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("总评成绩").Style(s.FontSize(11.5), s.TextColor(theme.C.TextTertiary))
					if g.XNM != "" && g.XQM != "" {
						widgets.NumericTextStatic(jwxt.TermShortLabel(domain.Term{XNM: g.XNM, XQM: g.XQM}), s.FontSize(12), s.TextColor(theme.C.TextSecondary))
					}
				})
				widgets.NumericTextStatic(orDash(g.Score), s.FontSize(26), s.FontWeight(s.Semibold), s.TextColor(scoreColor), s.Shrink(0))
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.C.Hairline))

			ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				gradeDetailCell("学分", fmt.Sprintf("%.1f", g.Credit), true)
				gradeDetailCell("绩点", gpaStr, true)
			})
			if g.CourseType != "" || g.ExamMode != "" {
				ui.Row().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
					gradeDetailCell("类别", orDash(g.CourseType), false)
					gradeDetailCell("考核方式", orDash(g.ExamMode), false)
				})
			}
		})

		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Text("成绩组成").Style(s.FontSize(12), s.TextColor(theme.C.TextTertiary))
			ui.Show(delayedLoading.Get, func() {
				widgets.SkeletonCard(3)
			}, func() {
				ui.Show(func() bool { return len(st.GradeDetails.Get()) == 0 }, func() {
					widgets.EmptyState(widgets.EmptyRow, "info", "暂无分项成绩明细", "")
				}, func() {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Radius(theme.RadiusMD),
						s.Background(theme.C.StackSurface1),
						s.Overflow(s.Clip),
					).Children(func() {
						ui.For(st.GradeDetails.Get, func(item domain.GradeDetailItem) string {
							return item.Name + "|" + item.Ratio + "|" + item.Score
						}, func(item domain.GradeDetailItem) {
							ui.Row().Style(
								s.Width(s.Fill),
								s.Padding(10, 14),
								s.Gap(8),
								s.Align(s.Center),
								s.BorderWidth(s.Pad(0, 0, 1, 0)),
								s.BorderColor(theme.C.HairlineSoft),
							).Children(func() {
								ui.Text(item.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(theme.C.TextPrimary))
								if item.Ratio != "" {
									widgets.NumericTextStatic(item.Ratio, s.FontSize(12), s.TextColor(theme.C.TextTertiary), s.Shrink(0))
								}
								widgets.NumericTextStatic(item.Score, s.Width(52), s.Shrink(0), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary), s.TextAlign(s.End))
							})
						})
					})
				})
			})
		})
	})
}

func gradeDetailCell(label, value string, numeric bool) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
		ui.Text(label).Style(s.FontSize(11.5), s.TextColor(theme.C.TextTertiary))
		if numeric {
			widgets.NumericTextStatic(value, s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary))
		} else {
			ui.Text(value).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary))
		}
	})
}

func examsListView(st *State) {
	ui.Show(func() bool { return st.TermLoading.Get() && len(st.Exams.Get()) == 0 }, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(4, 0)).Children(func() {
			widgets.SkeletonCard(3)
		})
	}, func() {
		ui.Show(func() bool { return len(st.Exams.Get()) == 0 }, func() {
			widgets.EmptyState(widgets.EmptyPage, "calendar-x", "暂无考试安排", "")
		}, func() {
			ui.ScrollView().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Padding(0, theme.ScrollbarSafeInset, 24, 0),
			).Children(func() {
				ui.Dynamic(func() {
					now := time.Now()
					sorted := jwxt.SortExamsForDisplay(st.Exams.Get(), now)
					defaultCampus := dominantExamCampus(sorted)
					ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapItem)).Children(func() {
						for _, e := range sorted {
							examCard(e, defaultCampus, now)
						}
					})
				})
			})
		})
	})
}

// dominantExamCampus returns the most common non-empty campus across term exams
// so room pills can omit repetitive campus prefixes (1:1 Android AcademicScreen).
func dominantExamCampus(exams []domain.Exam) string {
	counts := make(map[string]int, len(exams))
	for _, e := range exams {
		if c := jwxt.SplitExamPlace(e.Location).Campus; c != "" {
			counts[c]++
		}
	}
	var best string
	bestCount := 0
	for c, n := range counts {
		if n > bestCount || (n == bestCount && (best == "" || c < best)) {
			best = c
			bestCount = n
		}
	}
	return best
}

func examCard(e domain.Exam, defaultCampus string, now time.Time) {
	schedule, hasSched := jwxt.ParseExamSchedule(e.TimeText)
	place := jwxt.SplitExamPlace(e.Location)
	countdown, urgent, past := jwxt.ExamCountdown(e.Timestamp, now)
	unreleased := jwxt.IsExamUnreleased(e.TimeText) || jwxt.IsExamUnreleased(e.Location)

	monthDay := "—"
	if hasSched && schedule.MonthDay != "" {
		monthDay = schedule.MonthDay
	}
	timeRange := "待定"
	if hasSched && schedule.TimeRange != "" {
		timeRange = schedule.TimeRange
	} else if raw := strings.TrimSpace(e.TimeText); raw != "" && !jwxt.IsExamUnreleased(raw) {
		timeRange = raw
	}

	dateColor := theme.C.TextPrimary
	titleColor := theme.C.TextPrimary
	if past {
		dateColor = theme.C.TextTertiary
		titleColor = theme.C.TextSecondary
	}

	cleanName := jwxt.CleanCourseName(e.Name)
	if cleanName == "" {
		cleanName = e.Name
	}

	var pills []string
	if place.Room != "" {
		pills = append(pills, place.Room)
	}
	if seat := strings.TrimSpace(e.Seat); !unreleased && seat != "" && !jwxt.IsExamUnreleased(seat) {
		pills = append(pills, "座位 "+seat)
	}
	if place.Campus != "" && place.Campus != defaultCampus {
		pills = append(pills, place.Campus)
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(14, 16),
		s.Align(s.Center),
		s.Radius(theme.RadiusLG),
		s.Background(theme.C.CardSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.C.CardStroke),
	).Children(func() {
		// Left column (88 DIP): MM/DD + HH:MM-HH:MM
		ui.Column().Style(s.Width(88), s.Shrink(0), s.Gap(2)).Children(func() {
			widgets.NumericTextStatic(monthDay,
				s.FontSize(20),
				s.FontWeight(s.Semibold),
				s.TextColor(dateColor),
				s.SingleLine(true),
			)
			widgets.NumericTextStatic(timeRange,
				s.FontSize(11.5),
				s.TextColor(theme.C.TextSecondary),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
		})

		// Crisp 1px x 34 DIP vertical hairline divider
		ui.Box().Style(
			s.Width(1),
			s.Height(34),
			s.Shrink(0),
			s.Background(theme.C.Hairline),
			s.Margin(0, 12),
		)

		// Right column: course name + countdown badge, compact room/seat/campus pills
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text(cleanName).Style(
					s.Grow(1),
					s.MinWidth(0),
					s.FontSize(14.5),
					s.FontWeight(s.Semibold),
					s.TextColor(titleColor),
					s.MaxLines(2),
					s.Ellipsis("…"),
				)
				if countdown != "" {
					switch {
					case urgent:
						widgets.StatusBadge(countdown, "", widgets.BadgeUrgent)
					case past:
						ui.Box().Style(
							s.Height(22),
							s.Padding(0, 8),
							s.Radius(theme.RadiusSM),
							s.Background(theme.C.StackSurface1),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Shrink(0),
						).Children(func() {
							widgets.NumericTextStatic(countdown,
								s.FontSize(11.5),
								s.FontWeight(s.Medium),
								s.TextColor(theme.C.TextTertiary),
								s.NoWrap(true),
							)
						})
					default:
						widgets.StatusBadge(countdown, "", widgets.BadgeInk)
					}
				}
			})

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Wrap(true)).Children(func() {
				if len(pills) > 0 {
					for _, text := range pills {
						examTagPill(text, theme.C.TextTag)
					}
				} else {
					examTagPill("待定", theme.C.TextTertiary)
				}
			})
		})
	})
}

func examTagPill(text string, fg s.Color) {
	ui.Box().Style(
		s.Padding(3, 8),
		s.Radius(6),
		s.Background(theme.C.GlassControl),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		widgets.NumericTextStatic(text,
			s.FontSize(12),
			s.FontWeight(s.Medium),
			s.TextColor(fg),
			s.NoWrap(true),
		)
	})
}

func secondClassView(st *State) {
	filtered := func() []domain.SecondClassGrade {
		all := st.SecondClassGrades.Get()
		term := st.SelectedTerm.Get()
		if term.XNM == "" || term.XQM == "" {
			return all
		}
		out := make([]domain.SecondClassGrade, 0, len(all))
		for _, sc := range all {
			if sc.XNM == term.XNM && sc.XQM == term.XQM {
				out = append(out, sc)
			}
		}
		return out
	}

	ui.Show(func() bool { return len(filtered()) == 0 }, func() {
		widgets.EmptyState(widgets.EmptyPage, "sparkle", "暂无第二类课", "")
	}, func() {
		ui.ScrollView().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(0, theme.ScrollbarSafeInset, 24, 0),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapItem)).Children(func() {
				ui.Text(func() string {
					list := filtered()
					passed := 0
					for _, sc := range list {
						if strings.TrimSpace(sc.Score) == "通过" {
							passed++
						}
					}
					return fmt.Sprintf("第二类课 · 共 %d 门 · 通过 %d 门", len(list), passed)
				}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.C.TextTertiary), s.Padding(0, 4), theme.Tabular())

				ui.For(filtered, func(sc domain.SecondClassGrade) string { return sc.ID }, func(sc domain.SecondClassGrade) {
					widgets.CardStyled(s.Of(s.Padding(14, 16), s.Gap(8)), func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
								ui.Text(jwxt.CleanCourseName(sc.Name)).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary))
								if sc.Belonging != "" || sc.Category != "" {
									sub := sc.Belonging
									if sub == "" {
										sub = sc.Category
									}
									ui.Text(sub).Style(s.FontSize(11.5), s.TextColor(theme.C.TextTertiary))
								}
							})
							widgets.NumericTextStatic(orDash(sc.Score), s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary), s.Shrink(0))
						})
						ui.Row().Style(s.Align(s.Center), s.Gap(14)).Children(func() {
							termLabel := sc.TermText
							if sc.XNM != "" && sc.XQM != "" {
								termLabel = jwxt.TermShortLabel(domain.Term{XNM: sc.XNM, XQM: sc.XQM})
							}
							if termLabel != "" {
								widgets.NumericTextStatic(termLabel, s.FontSize(12), s.TextColor(theme.C.TextMeta))
							}
							if sc.Teacher != "" {
								ui.Text(sc.Teacher).Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary))
							}
							if sc.Hours != "" {
								widgets.NumericTextStatic(sc.Hours+" 学时", s.FontSize(12), s.TextColor(theme.C.TextTertiary))
							}
						})
					})
				})
			})
		})
	})
}

func orDash(v string) string {
	t := strings.TrimSpace(v)
	if t == "" {
		return "—"
	}
	return t
}
