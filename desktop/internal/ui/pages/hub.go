package pages

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/widgets"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// HubPage renders the 1:1 Android Editorial Frosted-Glass Bento page ("功能"):
//   - Header: "功能" (22 DIP Bold) + dynamic HeaderFocusPill
//   - Section 1 (砺儒云): Hero 作业 card with CompletionRing + up to 3 pending rows; 2-col 课件 & 公告
//   - Section 2 (学业): inline term picker + 2-col 成绩 (GPA + ScoreSparkBars) & 考试 (live countdown + room pill) + 学业进度 banner
//   - Section 3 (教务服务): 2x2 grid (教学评价, 教材信息, 电子证明, 收件箱) + compact AI 助手 card
func HubPage(st *State) {
	if st == nil {
		return
	}

	openSub := func(sub string, route domain.Route, fn func()) {
		if fn != nil {
			fn()
		}
		st.HubSubPage.Set(sub)
		if st.Actions.OnNavigate != nil {
			st.Actions.OnNavigate(route)
		} else {
			st.Route.Set(route)
		}
	}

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

	ui.ScrollView().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(8, 16, 108, 16),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(20)).Children(func() {
			// 0. Header: "功能" + right HeaderFocusPill
			hubPageHeader(st, openSub)

			// 1. 砺儒云 section (Hero 作业 + 2-col 课件 / 公告)
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				hubEyebrow("砺儒云", func() string {
					as := st.Assignments.Get()
					if len(as) == 0 {
						return "Moodle"
					}
					pending := 0
					for _, a := range as {
						if !a.Submitted {
							pending++
						}
					}
					if pending == 0 {
						return "全部已完成"
					}
					return fmt.Sprintf("已完成 %d / %d", len(as)-pending, len(as))
				})

				// Hero: 作业 GlassCard with CompletionRing + up to 3 pending rows
				hubAssignmentsHero(st, func() {
					openSub("moodle", domain.RouteMoodle, func() { st.MoodleTab.Set(0) })
				})

				// Dual compact row: 课件 + 公告
				ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						widgets.GlassCard(20, s.Of(s.Padding(14, 16), s.Gap(10)), func() {
							openSub("moodle", domain.RouteMoodle, func() { st.MoodleTab.Set(2) })
						}, func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
								hubToneIcon("folder-open", theme.ToneAt(5), true)
								ui.Row().Style(s.Align(s.End), s.Gap(2)).Children(func() {
									widgets.NumericText(func() string {
										return fmt.Sprintf("%d", len(st.MoodleFiles.Get()))
									}, s.FontSize(22), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
									ui.Show(func() bool { return len(st.MoodleFiles.Get()) > 0 }, func() {
										ui.Text("份").Style(s.FontSize(11), s.TextColor(theme.C.TextSecondary), s.PaddingBottom(2))
									})
								})
							})
							ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
								ui.Text("课件").Style(s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
								ui.Text(func() string {
									files := st.MoodleFiles.Get()
									if len(files) == 0 {
										return "暂无课程课件"
									}
									courses := map[int64]struct{}{}
									for _, f := range files {
										courses[f.CourseID] = struct{}{}
									}
									return fmt.Sprintf("覆盖 %d 门课程", len(courses))
								}).Style(s.FontSize(11.5), s.TextColor(theme.C.TextMeta), s.SingleLine(true), s.Ellipsis("…"), theme.Tabular())
							})
						})
					})

					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						widgets.GlassCard(20, s.Of(s.Padding(14, 16), s.Gap(10)), func() {
							openSub("moodle", domain.RouteMoodle, func() { st.MoodleTab.Set(1) })
						}, func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
								hubToneIcon("bell", theme.ToneAt(3), true)
								ui.Row().Style(s.Align(s.End), s.Gap(2)).Children(func() {
									widgets.NumericText(func() string {
										return fmt.Sprintf("%d", len(st.Announcements.Get())+len(st.Quizzes.Get()))
									}, s.FontSize(22), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
									ui.Show(func() bool { return len(st.Announcements.Get())+len(st.Quizzes.Get()) > 0 }, func() {
										ui.Text("条").Style(s.FontSize(11), s.TextColor(theme.C.TextSecondary), s.PaddingBottom(2))
									})
								})
							})
							ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
								ui.Text("公告").Style(s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
								ui.Text(func() string {
									anns := st.Announcements.Get()
									if len(anns) > 0 {
										latest := anns[0]
										for _, a := range anns[1:] {
											if a.Created > latest.Created {
												latest = a
											}
										}
										if subj := strings.TrimSpace(latest.Subject); subj != "" {
											return subj
										}
									}
									if qs := st.Quizzes.Get(); len(qs) > 0 {
										if name := strings.TrimSpace(qs[0].Name); name != "" {
											return name
										}
									}
									return "近期暂无课程公告"
								}).Style(s.FontSize(11.5), s.TextColor(theme.C.TextMeta), s.SingleLine(true), s.Ellipsis("…"))
							})
						})
					})
				})
			})

			// 2. 学业 section (+ inline semester selector pill)
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(0, 2)).Children(func() {
					ui.Text("学业").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextSecondary))
					ui.Show(func() bool { return len(st.Terms.Get()) > 0 }, func() {
						ui.SelectNamed(termKey, func() []string {
							terms := st.Terms.Get()
							keys := make([]string, 0, len(terms))
							for _, t := range terms {
								keys = append(keys, jwxt.TermKey(t))
							}
							return keys
						}, func(k string) string {
							for _, t := range st.Terms.Peek() {
								if jwxt.TermKey(t) == k {
									return jwxt.TermShortLabel(t)
								}
							}
							return k
						}).Label("学期").Style(
							s.Height(28),
							s.FontSize(12),
							s.Radius(12),
							s.Background(theme.C.GlassControl),
							s.BorderColor(theme.C.Hairline),
							theme.Tabular(),
						)
					})
				})

				// Dual metric row: 成绩 + 考试
				ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					// 成绩 card: big GPA + ScoreSparkBars
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						hubGradesTile(st, func() {
							openSub("grades", domain.RouteGrades, func() { st.GradesTab.Set(0) })
						})
					})

					// 考试 card: live countdown hero + next exam name + room pill
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						hubExamsTile(st, func() {
							openSub("exams", domain.RouteGrades, func() { st.GradesTab.Set(1) })
						})
					})
				})

				// Full-width 学业进度 banner card with GPA badge + CompletionRing
				hubAcademicBanner(st, func() {
					openSub("academic", domain.RouteTools, func() { st.ToolsTab.Set(0) })
				})
			})

			// 3. 教务服务 section: 2x2 grid + compact AI 助手 entry
			ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
				hubEyebrow("教务服务", func() string { return "按需查看" })

				ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						hubServiceTile("star", theme.ToneAt(2), "教学评价", func() string {
							stats := st.EvalStats.Get()
							if stats.Pending > 0 {
								return fmt.Sprintf("%d 门待评", stats.Pending)
							}
							return "查看评教"
						}, func() {
							openSub("eval", domain.RouteTools, func() { st.ToolsTab.Set(4) })
						})
					})
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						hubServiceTile("book-text", theme.ToneAt(0), "教材信息", func() string {
							n := len(st.Textbooks.Get())
							if n == 0 {
								return "暂无教材"
							}
							return fmt.Sprintf("%d 本教材", n)
						}, func() {
							openSub("textbooks", domain.RouteTools, func() { st.ToolsTab.Set(2) })
						})
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						hubServiceTile("certificate", theme.ToneAt(1), "电子证明", func() string {
							return "成绩单与在读"
						}, func() {
							openSub("cert", domain.RouteTools, func() { st.ToolsTab.Set(1) })
						})
					})
					ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
						hubServiceTile("inbox", theme.ToneAt(3), "收件箱", func() string {
							n := st.UnreadCount.Get()
							if n > 0 {
								return fmt.Sprintf("%d 条未读", n)
							}
							return "暂无未读"
						}, func() {
							openSub("inbox", domain.RouteTools, func() { st.ToolsTab.Set(3) })
						})
					})
				})

				// Compact "AI 助手" entry linking to RoutePlugins
				widgets.GlassCard(18, s.Of(s.Padding(12, 16), s.Gap(0)), func() {
					openSub("plugins", domain.RoutePlugins, nil)
				}, func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
						ui.Box().Style(
							s.Size(36),
							s.Shrink(0),
							s.Radius(10),
							s.Background(theme.C.GlassControl),
							s.Align(s.Center),
							s.Justify(s.Center),
						).Children(func() {
							ui.Icon(icons.Duotone("plug")).Style(s.Size(19), s.TextColor(theme.C.TextPrimary))
						})

						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
								ui.Text("AI 助手").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
								ui.Dynamic(func() {
									ps := st.PluginStatus.Get()
									if ps.State == plugin.Ready {
										widgets.DotBadge(theme.C.Success, 6)
									} else if st.MoodleTokenBound.Get() {
										widgets.DotBadge(theme.C.UrgentAccent, 6)
									} else {
										widgets.DotBadge(theme.C.TextTertiary, 6)
									}
								})
							})
							ui.Text(func() string {
								if !st.MoodleTokenBound.Get() {
									return "砺儒云 MCP · 绑定后即可接入 AI 工具"
								}
								avail := 0
								tools := st.PluginTools.Get()
								for _, t := range tools {
									if t.Available {
										avail++
									}
								}
								return fmt.Sprintf("砺儒云 MCP · %d/%d 项能力可用", avail, len(tools))
							}).Style(s.FontSize(11.5), s.TextColor(theme.C.TextSecondary), s.SingleLine(true), s.Ellipsis("…"), theme.Tabular())
						})

						ui.Icon(icons.Line("chevron-right")).Style(s.Size(14), s.TextColor(theme.C.TextTertiary), s.Shrink(0))
					})
				})
			})
		})
	})
}

func hubPageHeader(st *State, openSub func(string, domain.Route, func())) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Padding(10, 4, 2, 4),
		s.Gap(10),
	).Children(func() {
		ui.Text("功能").Style(
			s.FontSize(22),
			s.FontWeight(s.Bold),
			s.TextColor(theme.C.TextPrimary),
			s.NoWrap(true),
		)

		ui.Dynamic(func() {
			now := time.Now()
			nowMs := now.UnixMilli()

			// Priority 1: urgent assignments within 48h
			urgent := 0
			for _, a := range st.Assignments.Get() {
				if !a.Submitted && a.DueDate > nowMs && time.Duration(a.DueDate-nowMs)*time.Millisecond <= moodleUrgentWindow {
					urgent++
				}
			}
			if urgent > 0 {
				hubFocusPill(fmt.Sprintf("%d 项作业临期", urgent), theme.C.UrgentAccent, true, func() {
					openSub("moodle", domain.RouteMoodle, func() { st.MoodleTab.Set(0) })
				})
				return
			}

			// Priority 2: exam within 14 calendar days
			var nextExam *domain.Exam
			for _, e := range st.Exams.Get() {
				if e.Timestamp > nowMs && (nextExam == nil || e.Timestamp < nextExam.Timestamp) {
					cp := e
					nextExam = &cp
				}
			}
			if nextExam != nil {
				days := hubCalendarDaysUntil(nextExam.Timestamp, now)
				if days <= 14 {
					label := fmt.Sprintf("距考试 %d 天", days)
					if days <= 0 {
						label = "今日有考试"
					}
					accent := s.LightDark(theme.ToneAt(0).LightContent, theme.ToneAt(0).DarkContent)
					hubFocusPill(label, accent, true, func() {
						openSub("exams", domain.RouteGrades, func() { st.GradesTab.Set(1) })
					})
					return
				}
			}

			// Priority 3: pending course evaluations
			if pending := st.EvalStats.Get().Pending; pending > 0 {
				accent := s.LightDark(theme.ToneAt(2).LightContent, theme.ToneAt(2).DarkContent)
				hubFocusPill(fmt.Sprintf("%d 门待评教", pending), accent, true, func() {
					openSub("eval", domain.RouteTools, func() { st.ToolsTab.Set(4) })
				})
				return
			}

			// Fallback: current term short label
			term := st.SelectedTerm.Get()
			if term.XNM == "" {
				term = st.TimetableTerm.Get()
			}
			if term.XNM == "" {
				term = jwxt.CurrentTerm(now)
			}
			hubFocusPill(jwxt.TermShortLabel(term), theme.C.TextSecondary, false, nil)
		})
	})
}

func hubFocusPill(text string, accent s.Color, hasDot bool, onClick func()) {
	bg := theme.C.GlassControl
	if hasDot {
		bg = accent.Alpha(0.13)
	}
	pill := ui.Row().Style(
		s.Align(s.Center),
		s.Gap(6),
		s.Padding(5, 10),
		s.Radius(12),
		s.Background(bg),
		s.Shrink(0),
	)
	if onClick != nil {
		pill.Role(ui.RoleButton).Focusable().Label(text).OnClick(onClick).Style(s.Cursor(s.CursorPointer))
	}
	pill.Children(func() {
		if hasDot {
			widgets.DotBadge(accent, 5)
		}
		weight := s.Medium
		if hasDot {
			weight = s.Semibold
		}
		ui.Text(text).Style(
			s.FontSize(11.5),
			s.FontWeight(weight),
			s.TextColor(accent),
			s.NoWrap(true),
			theme.Tabular(),
		)
	})
}

func hubAssignmentsHero(st *State, onClick func()) {
	ringProgress := func() float32 {
		as := st.Assignments.Get()
		if len(as) == 0 {
			return 0
		}
		done := 0
		for _, a := range as {
			if a.Submitted {
				done++
			}
		}
		return float32(done) / float32(len(as))
	}

	widgets.GlassCard(22, s.Of(s.Padding(16, 18), s.Gap(10)), onClick, func() {
		// Top bar: icon + "作业" + urgent badge + chevron
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			hubToneIcon("clipboard-check", theme.ToneAt(0), true)
			ui.Text("作业").Style(s.FontSize(14.5), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary), s.Grow(1))
			ui.Dynamic(func() {
				nowMs := time.Now().UnixMilli()
				urgent := 0
				for _, a := range st.Assignments.Get() {
					if !a.Submitted && a.DueDate > nowMs && time.Duration(a.DueDate-nowMs)*time.Millisecond <= moodleUrgentWindow {
						urgent++
					}
				}
				if urgent > 0 {
					widgets.StatusBadge(fmt.Sprintf("%d 项 48h 内", urgent), "flame", widgets.BadgeUrgent)
				}
			})
			ui.Icon(icons.Line("chevron-right")).Style(s.Size(13), s.TextColor(theme.C.TextTertiary))
		})

		// Primary metric + right CompletionRing
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			ui.Row().Style(s.Align(s.End), s.Gap(5)).Children(func() {
				widgets.NumericText(func() string {
					pending := 0
					for _, a := range st.Assignments.Get() {
						if !a.Submitted {
							pending++
						}
					}
					return fmt.Sprintf("%d", pending)
				}, s.FontSize(30), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
				ui.Text(func() string {
					as := st.Assignments.Get()
					pending := 0
					for _, a := range as {
						if !a.Submitted {
							pending++
						}
					}
					if pending == 0 && len(as) > 0 {
						return "项待交 · 已清空"
					}
					return "项待提交"
				}).Style(s.FontSize(13), s.TextColor(theme.C.TextSecondary), s.PaddingBottom(4))
			})

			ui.Show(func() bool { return len(st.Assignments.Get()) > 0 }, func() {
				ui.Box().Style(s.Size(44), s.Align(s.Center), s.Justify(s.Center), s.Shrink(0)).Children(func() {
					widgets.CompletionRing(ringProgress, 44, 4.5, theme.C.Ink)
					widgets.NumericText(func() string {
						return fmt.Sprintf("%d%%", int(ringProgress()*100))
					}, s.FontSize(10.5), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
				})
			})
		})

		// Pending assignment preview list (up to 3 rows)
		ui.Dynamic(func() {
			as := st.Assignments.Get()
			now := time.Now()
			var pending []domain.Assignment
			for _, a := range as {
				if !a.Submitted {
					pending = append(pending, a)
				}
			}
			if len(pending) == 0 {
				if len(as) == 0 {
					ui.Text("暂无待提交作业").Style(s.FontSize(12), s.TextColor(theme.C.TextTertiary))
				} else {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.C.HairlineSoft))
					ui.Text(fmt.Sprintf("本学期 %d 项作业已全部提交", len(as))).Style(s.FontSize(12), s.TextColor(theme.C.TextMeta), theme.Tabular())
				}
				return
			}
			sort.SliceStable(pending, func(i, j int) bool {
				di, dj := pending[i].DueDate, pending[j].DueDate
				if di <= 0 {
					return false
				}
				if dj <= 0 {
					return true
				}
				return di < dj
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.C.HairlineSoft))
			limit := len(pending)
			if limit > 3 {
				limit = 3
			}
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				for _, item := range pending[:limit] {
					a := item
					var rem time.Duration
					urgent := false
					dueLabel := "无截止"
					if a.DueDate > 0 {
						rem = time.UnixMilli(a.DueDate).Sub(now)
						urgent = rem > 0 && rem <= moodleUrgentWindow
						dueLabel = formatCourseAssignRemaining(rem)
					}
					dueColor := theme.C.TextSecondary
					dueWeight := s.Medium
					if urgent {
						dueColor = theme.C.UrgentAccent
						dueWeight = s.Semibold
					}
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						if urgent {
							ui.Box().Style(
								s.Width(3),
								s.Height(22),
								s.Radius(2),
								s.Background(theme.C.UrgentAccent),
								s.Shrink(0),
							)
						}
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
							ui.Text(a.Name).Style(
								s.FontSize(13),
								s.FontWeight(s.Medium),
								s.TextColor(theme.C.TextPrimary),
								s.SingleLine(true),
								s.Ellipsis("…"),
							)
							if cn := jwxt.CleanCourseName(a.CourseName); cn != "" {
								ui.Text(cn).Style(s.FontSize(11), s.TextColor(theme.C.TextMeta), s.SingleLine(true), s.Ellipsis("…"))
							}
						})
						widgets.NumericTextStatic(dueLabel, s.FontSize(12), s.FontWeight(dueWeight), s.TextColor(dueColor), s.Shrink(0))
					})
				}
				if len(pending) > 3 {
					ui.Text(fmt.Sprintf("其余 %d 项待提交 · 点击查看全部", len(pending)-3)).Style(
						s.FontSize(11),
						s.TextColor(theme.C.TextTertiary),
						theme.Tabular(),
					)
				}
			})
		})
	})
}

func hubGradesTile(st *State, onClick func()) {
	sparkScores := func() []float64 {
		grades := st.Grades.Get()
		if len(grades) == 0 {
			return nil
		}
		out := make([]float64, 0, min(8, len(grades)))
		for _, g := range grades {
			if g.ScoreValue > 0 {
				out = append(out, g.ScoreValue)
			} else if g.GPA > 0 {
				out = append(out, min(100.0, 50.0+g.GPA*10.0))
			}
			if len(out) >= 8 {
				break
			}
		}
		return out
	}

	widgets.GlassCard(20, s.Of(s.Padding(14, 16), s.Gap(8), s.Height(154)), onClick, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
			hubToneIcon("chart-column-increasing", theme.ToneAt(1), false)
			ui.Text("成绩").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary), s.Grow(1))
			ui.Icon(icons.Line("chevron-right")).Style(s.Size(12), s.TextColor(theme.C.TextTertiary))
		})

		widgets.NumericText(func() string {
			grades := st.Grades.Get()
			if len(grades) == 0 {
				return "--"
			}
			var sum, cred float64
			for _, g := range grades {
				if g.GPA >= 0 && g.Credit > 0 {
					cred += g.Credit
					sum += g.GPA * g.Credit
				}
			}
			if cred <= 0 {
				return "--"
			}
			return fmt.Sprintf("%.2f", sum/cred)
		}, s.FontSize(28), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))

		widgets.NumericText(func() string {
			grades := st.Grades.Get()
			if len(grades) == 0 {
				return "加权绩点"
			}
			var cred float64
			for _, g := range grades {
				cred += g.Credit
			}
			return fmt.Sprintf("%d 门 · %.1f 学分", len(grades), cred)
		}, s.FontSize(11.5), s.TextColor(theme.C.TextMeta))

		ui.Spacer()

		ui.Show(func() bool { return len(sparkScores()) > 0 }, func() {
			widgets.ScoreSparkBars(sparkScores, 22)
		}, func() {
			ui.Text("本学期暂无成绩").Style(s.FontSize(11.5), s.TextColor(theme.C.TextTertiary))
		})
	})
}

func hubExamsTile(st *State, onClick func()) {
	widgets.GlassCard(20, s.Of(s.Padding(14, 16), s.Gap(8), s.Height(154)), onClick, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7)).Children(func() {
			hubToneIcon("clipboard-check", theme.ToneAt(4), false)
			ui.Text("考试").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary), s.Grow(1))
			ui.Icon(icons.Line("chevron-right")).Style(s.Size(12), s.TextColor(theme.C.TextTertiary))
		})

		ui.Dynamic(func() {
			now := time.Now()
			nowMs := now.UnixMilli()
			exams := st.Exams.Get()

			var nextExam *domain.Exam
			upcoming := 0
			unscheduled := 0
			for _, e := range exams {
				if e.Timestamp > nowMs {
					upcoming++
					if nextExam == nil || e.Timestamp < nextExam.Timestamp {
						cp := e
						nextExam = &cp
					}
				} else if e.Timestamp <= 0 {
					unscheduled++
				}
			}
			allPast := len(exams) > 0 && upcoming == 0 && unscheduled == 0

			heroText := "--"
			heroSize := float32(28)
			heroColor := theme.C.TextTertiary
			subText := "暂无待考"
			roomTag := ""

			switch {
			case nextExam != nil:
				label, urgent, _ := jwxt.ExamCountdown(nextExam.Timestamp, now)
				if label == "" {
					label = "今日"
				}
				heroText = label
				if len([]rune(label)) > 3 {
					heroSize = 22
				}
				heroColor = theme.C.TextPrimary
				if urgent {
					heroColor = theme.C.UrgentAccent
				}
				subText = jwxt.CleanCourseName(nextExam.Name)
				place := jwxt.SplitExamPlace(nextExam.Location)
				var parts []string
				if place.Room != "" {
					parts = append(parts, place.Room)
				}
				if seat := strings.TrimSpace(nextExam.Seat); seat != "" && !jwxt.IsExamUnreleased(seat) {
					parts = append(parts, seat+"座")
				}
				if len(parts) > 0 {
					roomTag = strings.Join(parts, " · ")
				} else {
					roomTag = fmt.Sprintf("待考 %d 场", upcoming)
				}
			case unscheduled > 0:
				heroText = fmt.Sprintf("%d 门", unscheduled)
				heroSize = 24
				heroColor = theme.C.TextPrimary
				subText = "考试时间待定"
				roomTag = "待公布考场"
			case allPast:
				heroText = "已结束"
				heroSize = 22
				heroColor = theme.C.TextPrimary
				subText = fmt.Sprintf("共 %d 场考试", len(exams))
				roomTag = "本学期已结束"
			}

			widgets.NumericTextStatic(heroText, s.FontSize(heroSize), s.FontWeight(s.Semibold), s.TextColor(heroColor))
			ui.Text(subText).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.C.TextSecondary), s.SingleLine(true), s.Ellipsis("…"))
			ui.Spacer()
			if roomTag != "" {
				ui.Box().Style(
					s.AlignSelf(s.Start),
					s.Padding(3, 8),
					s.Radius(7),
					s.Background(theme.C.GlassControl),
				).Children(func() {
					ui.Text(roomTag).Style(s.FontSize(11), s.TextColor(theme.C.TextTag), s.SingleLine(true), s.Ellipsis("…"), theme.Tabular())
				})
			} else {
				ui.Text("放考后自动同步").Style(s.FontSize(11), s.TextColor(theme.C.TextTertiary))
			}
		})
	})
}

func hubAcademicBanner(st *State, onClick func()) {
	ratioFn := func() float32 {
		ov := st.AcademicOverview.Get()
		if ov == nil || ov.RequiredCredits <= 0 {
			return 0
		}
		r := float32(ov.EarnedCredits / ov.RequiredCredits)
		if r < 0 {
			return 0
		}
		if r > 1 {
			return 1
		}
		return r
	}

	widgets.GlassCard(20, s.Of(s.Padding(14, 18), s.Gap(0)), onClick, func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(14)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text("学业进度").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
					ui.Dynamic(func() {
						ov := st.AcademicOverview.Get()
						if ov != nil && strings.TrimSpace(ov.GPA) != "" {
							widgets.StatusBadge("GPA "+strings.TrimSpace(ov.GPA), "", widgets.BadgeNeutral)
						}
					})
				})

				ui.Row().Style(s.Align(s.End), s.Gap(4)).Children(func() {
					widgets.NumericText(func() string {
						ov := st.AcademicOverview.Get()
						if ov == nil || ov.RequiredCredits <= 0 {
							return "--"
						}
						return fmt.Sprintf("%.1f", ov.EarnedCredits)
					}, s.FontSize(24), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
					ui.Text(func() string {
						ov := st.AcademicOverview.Get()
						if ov == nil || ov.RequiredCredits <= 0 {
							return "点击查看培养方案"
						}
						return fmt.Sprintf("/ %.1f 学分", ov.RequiredCredits)
					}).Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary), s.PaddingBottom(3), theme.Tabular())
				})

				ui.Text(func() string {
					ov := st.AcademicOverview.Get()
					if ov == nil {
						return "毕业学分与修读进度"
					}
					return fmt.Sprintf("已通过 %d 门课程", ov.PassedCount)
				}).Style(s.FontSize(11.5), s.TextColor(theme.C.TextMeta), s.SingleLine(true), s.Ellipsis("…"), theme.Tabular())
			})

			ui.Box().Style(s.Size(56), s.Align(s.Center), s.Justify(s.Center), s.Shrink(0)).Children(func() {
				widgets.CompletionRing(ratioFn, 56, 5, theme.C.Ink)
				widgets.NumericText(func() string {
					ov := st.AcademicOverview.Get()
					if ov == nil || ov.RequiredCredits <= 0 {
						return "--"
					}
					return fmt.Sprintf("%d%%", int(ratioFn()*100))
				}, s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
			})
		})
	})
}

func hubServiceTile(iconName string, tone theme.CourseTone, title string, subtitle func() string, onClick func()) {
	widgets.GlassCard(18, s.Of(s.Padding(14, 16), s.Gap(8)), onClick, func() {
		hubToneIcon(iconName, tone, false)
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
			ui.Text(subtitle).Style(s.FontSize(11.5), s.TextColor(theme.C.TextMeta), s.SingleLine(true), s.Ellipsis("…"), theme.Tabular())
		})
	})
}

func hubToneIcon(iconName string, tone theme.CourseTone, duotone bool) {
	fg := s.LightDark(tone.LightContent, tone.DarkContent)
	ui.Box().Style(
		s.Size(28),
		s.Shrink(0),
		s.Radius(9),
		s.Background(tone.Tint.Alpha(0.16)),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		if duotone {
			ui.Icon(icons.Duotone(iconName)).Style(s.Size(15), s.TextColor(fg))
		} else {
			ui.Icon(icons.Line(iconName)).Style(s.Size(15), s.TextColor(fg))
		}
	})
}

func hubEyebrow(title string, trailing func() string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(0, 2)).Children(func() {
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextSecondary))
		if trailing != nil {
			ui.Text(trailing).Style(s.FontSize(11.5), s.TextColor(theme.C.TextMeta), theme.Tabular())
		}
	})
}

func hubCalendarDaysUntil(targetMs int64, now time.Time) int {
	loc := now.Location()
	if loc == nil {
		loc = time.Local
	}
	target := time.UnixMilli(targetMs).In(loc)
	fromDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	toDay := time.Date(target.Year(), target.Month(), target.Day(), 0, 0, 0, 0, time.UTC)
	days := int(toDay.Sub(fromDay) / (24 * time.Hour))
	if days < 0 {
		return 0
	}
	return days
}
