package pages

import (
	"encoding/json"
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

const moodleUrgentWindow = 48 * time.Hour

// MoodlePage renders the split-pane Moodle workspace with course filter sidebar,
// 4-section tabs, scoped error banners with "moodle" fallback, clickable cards,
// and zero-idle file download spinners.
func MoodlePage(st *State) {
	errForTab := func(key string) string {
		errs := st.MoodleErrors.Get()
		if errs == nil {
			return ""
		}
		if msg := strings.TrimSpace(errs[key]); msg != "" {
			return msg
		}
		return strings.TrimSpace(errs["moodle"])
	}

	sectionKeys := [4]string{"assignments", "announcements", "files", "quizzes"}

	firstErrTab := func() int {
		errs := st.MoodleErrors.Get()
		if len(errs) == 0 {
			return -1
		}
		if strings.TrimSpace(errs["moodle"]) != "" {
			return st.MoodleTab.Peek()
		}
		for i, k := range sectionKeys {
			if strings.TrimSpace(errs[k]) != "" {
				return i
			}
		}
		return -1
	}

	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// Left course filter rail (220 DIP, hidden in vertical compact mode).
		ui.Show(func() bool { return !st.CompactVertical.Get() }, func() {
			ui.Column().Style(
				s.Width(220),
				s.Shrink(0),
				s.Height(s.Fill),
				s.Padding(theme.PadPage, 10, 0, 14),
				s.Gap(8),
				s.BorderWidth(s.Pad(0, 1, 0, 0)),
				s.BorderColor(theme.C.Hairline),
			).Children(func() {
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(0, 4, 20, 0)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						moodleCourseFilterRow(st, 0, "全部", s.Color{}, true)
						ui.For(st.MoodleCourses.Get, func(mc domain.MoodleCourse) int64 {
							return mc.ID
						}, func(mc domain.MoodleCourse) {
							clean := jwxt.CleanCourseName(mc.FullName)
							if clean == "" {
								clean = mc.ShortName
							}
							sw := theme.CourseColor(clean)
							dotCol := s.LightDark(sw.LightText, sw.DarkText)
							moodleCourseFilterRow(st, mc.ID, clean, dotCol, false)
						})
					})
				})
			})
		})

		// Right main pane
		ui.Column().Style(
			s.Grow(1),
			s.MinWidth(0),
			s.Height(s.Fill),
			s.Dynamic(func() s.Attr {
				if st.CompactVertical.Get() {
					return s.Padding(8, 12, 0, 12)
				}
				return s.Padding(theme.PadPage-4, theme.PadPage, 0, theme.PadPage)
			}),
			s.Gap(10),
		).Children(func() {
			// Clear labeled tabs (urgent-assignment dot strictly UrgentAccent; error indicator strictly Danger)
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(12),
				s.Shrink(0),
			).Children(func() {
				widgets.IconTabs(st.MoodleTab, "砺儒云分区", []widgets.IconTabItem{
					{
						ID:        "assignments",
						Icon:      "clipboard-check",
						Label:     "作业",
						Tooltip:   "作业",
						ShowLabel: true,
						BadgeDot: func() bool {
							now := time.Now().UnixMilli()
							for _, a := range st.Assignments.Get() {
								if !a.Submitted && a.DueDate > now && time.Duration(a.DueDate-now)*time.Millisecond <= moodleUrgentWindow {
									return true
								}
							}
							return false
						},
					},
					{
						ID:        "announcements",
						Icon:      "bell",
						Label:     "公告",
						Tooltip:   "公告",
						ShowLabel: true,
					},
					{
						ID:        "files",
						Icon:      "folder-open",
						Label:     "课件",
						Tooltip:   "课件",
						ShowLabel: true,
					},
					{
						ID:        "quizzes",
						Icon:      "timer",
						Label:     "测验",
						Tooltip:   "测验",
						ShowLabel: true,
					},
				})

				// Distinct Danger error indicator when another Moodle section has a sync error.
				ui.Show(func() bool {
					errIdx := firstErrTab()
					if errIdx < 0 {
						return false
					}
					curTab := st.MoodleTab.Get()
					return curTab < 0 || curTab >= len(sectionKeys) || errForTab(sectionKeys[curTab]) == ""
				}, func() {
					ui.Row().
						Role(ui.RoleButton).
						Focusable().
						Label("查看同步异常").
						Tooltip("部分分区同步失败，点击查看").
						OnClick(func() {
							if idx := firstErrTab(); idx >= 0 {
								st.MoodleTab.Set(idx)
							}
						}).
						Style(
							s.Height(26),
							s.Padding(0, 10),
							s.Gap(6),
							s.Align(s.Center),
							s.Radius(theme.RadiusSM),
							s.Background(theme.C.Danger.Alpha(0.10)),
							s.BorderWidth(1),
							s.BorderColor(theme.C.Danger.Alpha(0.24)),
							s.Cursor(s.CursorPointer),
							s.Shrink(0),
						).
						Children(func() {
							widgets.DotBadge(theme.C.Danger, 6)
							ui.Text("同步异常").Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(theme.C.Danger), s.NoWrap(true))
						})
				})
			})

			// Scoped error bar for the active section (falls back to global "moodle" error).
			ui.Show(func() bool {
				tab := st.MoodleTab.Get()
				if tab < 0 || tab >= len(sectionKeys) {
					return false
				}
				return errForTab(sectionKeys[tab]) != ""
			}, func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Padding(10, 14),
					s.Gap(8),
					s.Align(s.Center),
					s.Radius(theme.RadiusMD),
					s.Background(theme.C.Danger.Alpha(0.10)),
					s.BorderWidth(1),
					s.BorderColor(theme.C.Danger.Alpha(0.24)),
					s.Shrink(0),
				).Children(func() {
					widgets.DotBadge(theme.C.Danger, 7)
					ui.Icon(icons.Line("triangle-alert")).Style(s.Size(15), s.Shrink(0), s.TextColor(theme.C.Danger))
					ui.Text(func() string {
						tab := st.MoodleTab.Get()
						if tab < 0 || tab >= len(sectionKeys) {
							return ""
						}
						return errForTab(sectionKeys[tab])
					}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.TextColor(theme.C.Danger))
					widgets.Button("重试", widgets.ButtonOptions{Variant: widgets.VariantText, Size: widgets.SizeSM}, func() {
						if st.Actions.OnSyncMoodle != nil {
							st.Actions.OnSyncMoodle()
						}
					})
				})
			})

			// Active section content
			ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				ui.Show(func() bool { return st.MoodleTab.Get() == 0 }, func() {
					moodleAssignmentsView(st)
				})
				ui.Show(func() bool { return st.MoodleTab.Get() == 1 }, func() {
					moodleAnnouncementsView(st)
				})
				ui.Show(func() bool { return st.MoodleTab.Get() == 2 }, func() {
					moodleFilesView(st)
				})
				ui.Show(func() bool { return st.MoodleTab.Get() == 3 }, func() {
					moodleQuizzesView(st)
				})
			})
		})
	})
}

func moodleCourseFilterRow(st *State, id int64, name string, dotColor s.Color, isAll bool) {
	ui.Row().
		Role(ui.RoleButton).
		Focusable().
		Label(name).
		Tooltip(name).
		OnClick(func() {
			st.MoodleSelectedCourseID.Set(id)
		}).
		Style(
			s.Width(s.Fill),
			s.Height(34),
			s.Padding(0, 10),
			s.Gap(8),
			s.Align(s.Center),
			s.Radius(theme.RadiusSM),
			s.Cursor(s.CursorPointer),
			s.Dynamic(func() s.Attr {
				if st.MoodleSelectedCourseID.Get() == id {
					return s.Of(s.Background(theme.C.GlassSelected), s.TextColor(theme.C.TextPrimary))
				}
				return s.Of(s.Background(s.Transparent), s.TextColor(theme.C.TextSecondary))
			}),
			s.Hover(s.Background(theme.C.GlassControl), s.TextColor(theme.C.TextPrimary)),
			ui.Animate(motion.PillSlide()),
		).
		Children(func() {
			if isAll {
				ui.Icon(icons.Line("inbox")).Style(s.Size(14), s.Shrink(0))
			} else {
				widgets.DotBadge(dotColor, 7)
			}
			ui.Text(name).Style(
				s.Grow(1),
				s.MinWidth(0),
				s.FontSize(13),
				s.FontWeight(s.Medium),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
		})
}

func moodleAssignmentsView(st *State) {
	filtered := func() []domain.Assignment {
		cid := st.MoodleSelectedCourseID.Get()
		src := st.Assignments.Get()
		out := make([]domain.Assignment, 0, len(src))
		for _, a := range src {
			if cid != 0 && a.CourseID != cid {
				continue
			}
			out = append(out, a)
		}
		sort.SliceStable(out, func(i, j int) bool {
			di, dj := out[i].DueDate, out[j].DueDate
			if di <= 0 && dj <= 0 {
				return out[i].Name < out[j].Name
			}
			if di <= 0 {
				return false
			}
			if dj <= 0 {
				return true
			}
			return di < dj
		})
		return out
	}

	ui.Show(func() bool { return len(filtered()) == 0 }, func() {
		widgets.EmptyState(widgets.EmptyPage, "inbox", "暂无作业", "", widgets.EmptyAction{
			Label: "刷新",
			OnClick: func() {
				if st.Actions.OnSyncMoodle != nil {
					st.Actions.OnSyncMoodle()
				}
			},
		})
	}, func() {
		ui.ScrollView().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(2, theme.ScrollbarSafeInset, 24, 0),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapItem)).Children(func() {
				ui.For(filtered, func(a domain.Assignment) string { return a.ID }, func(a domain.Assignment) {
					assignmentCard(st, a)
				})
			})
		})
	})
}

func assignmentCard(st *State, a domain.Assignment) {
	cleanCourse := jwxt.CleanCourseName(a.CourseName)
	var dueLabel string
	var remaining time.Duration
	if a.DueDate > 0 {
		dueTime := time.UnixMilli(a.DueDate)
		dueLabel = dueTime.Format("01-02 15:04")
		remaining = time.Until(dueTime)
	} else {
		dueLabel = "无截止"
	}

	statusIcon := "circle-alert"
	statusTip := "待提交"
	statusColor := theme.C.TextTertiary
	statusExtra := ""
	switch {
	case a.Graded:
		statusIcon = "star"
		statusTip = "已批改"
		statusColor = theme.C.Success
		statusExtra = strings.TrimSpace(a.GradeText)
	case a.Submitted:
		statusIcon = "circle-check"
		statusTip = "已提交"
		statusColor = theme.C.Success
	case a.DueDate > 0 && remaining <= 0:
		statusIcon = "triangle-alert"
		statusTip = "已逾期"
		statusColor = theme.C.Danger
	case a.DueDate > 0 && remaining <= moodleUrgentWindow:
		statusIcon = "flame"
		statusTip = "即将截止"
		statusColor = theme.C.UrgentAccent
		statusExtra = formatRemainingCompact(remaining)
	}

	openDetail := func() {
		copyAssign := a
		st.SelectedAssignment.Set(&copyAssign)
		if st.Actions.OnOpenInspector != nil {
			st.Actions.OnOpenInspector(copyAssign.Name, func() {
				assignmentInspector(st, copyAssign)
			})
		}
	}

	ui.Column().
		Role(ui.RoleButton).
		Focusable().
		Label(a.Name + " " + statusTip).
		OnClick(openDetail).
		Style(
			s.Width(s.Fill),
			s.Padding(14, 16),
			s.Gap(10),
			s.Radius(theme.RadiusLG),
			s.Background(theme.C.CardSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.C.CardStroke),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.C.GlassRow)),
			s.Pressed(s.Y(1)),
			s.Dynamic(func() s.Attr {
				sel := st.SelectedAssignment.Get()
				if sel != nil && sel.ID == a.ID {
					return s.BorderColor(theme.C.Ink)
				}
				return s.Attr{}
			}),
			ui.Animate(motion.CardHover()),
		).
		Children(func() {
			// Top row: TL course+title / TR status icon + optional compact value
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					if cleanCourse != "" {
						ui.Text(cleanCourse).Style(
							s.FontSize(11.5),
							s.TextColor(theme.C.TextTertiary),
							s.SingleLine(true),
							s.Ellipsis("…"),
						)
					}
					ui.Text(a.Name).Style(
						s.FontSize(14),
						s.FontWeight(s.Medium),
						s.TextColor(theme.C.TextPrimary),
						s.MaxLines(2),
						s.Ellipsis("…"),
					)
				})

				ui.Row().
					Tooltip(statusTip).
					Style(s.Align(s.Center), s.Gap(5), s.Shrink(0), s.TextColor(statusColor)).
					Children(func() {
						ui.Icon(icons.Line(statusIcon)).Style(s.Size(16))
						if statusExtra != "" {
							widgets.NumericTextStatic(statusExtra, s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(statusColor))
						}
					})
			})

			// Bottom row: BL due date / BR chevron-right
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				widgets.NumericTextStatic(dueLabel, s.FontSize(12), s.TextColor(theme.C.TextMeta))
				ui.Icon(icons.Line("chevron-right")).Style(s.Size(15), s.TextColor(theme.C.TextTertiary))
			})
		})
}

func assignmentInspector(st *State, a domain.Assignment) {
	atts := a.Attachments
	if len(atts) == 0 && strings.TrimSpace(a.AttachmentsJSON) != "" {
		_ = json.Unmarshal([]byte(a.AttachmentsJSON), &atts)
	}

	badgeKind := widgets.BadgeNeutral
	badgeIcon := "circle-alert"
	badgeText := "待提交"
	switch {
	case a.Graded:
		badgeKind = widgets.BadgeSuccess
		badgeIcon = "star"
		badgeText = "已批改"
	case a.Submitted:
		badgeKind = widgets.BadgeSuccess
		badgeIcon = "circle-check"
		badgeText = "已提交"
	case a.DueDate > 0 && time.Until(time.UnixMilli(a.DueDate)) <= 0:
		badgeKind = widgets.BadgeDanger
		badgeIcon = "triangle-alert"
		badgeText = "已逾期"
	case a.DueDate > 0 && time.Until(time.UnixMilli(a.DueDate)) <= moodleUrgentWindow:
		badgeKind = widgets.BadgeUrgent
		badgeIcon = "flame"
		badgeText = formatRemainingCompact(time.Until(time.UnixMilli(a.DueDate)))
	}

	// Inspector header bar already displays a.Name; avoid repeating title or GradeText twice.
	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapGroup), s.Padding(4, 0, 16, 0)).Children(func() {
		ui.Column().Style(s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text(jwxt.CleanCourseName(a.CourseName)).Style(s.FontSize(12), s.TextColor(theme.C.TextTertiary), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
				widgets.StatusBadge(badgeText, badgeIcon, badgeKind)
			})
			if a.DueDate > 0 {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Icon(icons.Line("clock")).Style(s.Size(14), s.TextColor(theme.C.TextTertiary))
					widgets.NumericTextStatic(time.UnixMilli(a.DueDate).Format("2006-01-02 15:04"), s.FontSize(12.5), s.TextColor(theme.C.TextSecondary))
				})
			}
		})

		if a.Graded && strings.TrimSpace(a.GradeText) != "" {
			widgets.CardStyled(s.Of(s.Padding(12, 14), s.Background(theme.C.StackSurface1)), func() {
				ui.Row().Style(s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text("批改结果").Style(s.FontSize(12), s.TextColor(theme.C.TextTertiary))
					widgets.NumericTextStatic(strings.TrimSpace(a.GradeText), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
				})
			})
		}

		intro := jwxt.CleanText(a.Intro)
		if intro != "" {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text("说明").Style(s.FontSize(12), s.TextColor(theme.C.TextTertiary))
				ui.Text(intro).Style(
					s.FontSize(13.5),
					s.LineHeight(1.6),
					s.TextColor(theme.C.TextPrimary),
					s.MaxWidth(340),
				)
			})
		}

		if len(atts) > 0 {
			ui.Column().Style(s.Gap(8)).Children(func() {
				ui.Text("附件").Style(s.FontSize(12), s.TextColor(theme.C.TextTertiary))
				for _, att := range atts {
					item := att
					isDownloading := func() bool {
						cur := st.DownloadingID.Get()
						return cur != "" && (cur == item.ID || cur == item.URL)
					}
					ui.Row().Style(
						s.Width(s.Fill),
						s.Padding(10, 12),
						s.Gap(8),
						s.Align(s.Center),
						s.Radius(theme.RadiusMD),
						s.Background(theme.C.StackSurface1),
					).Children(func() {
						ui.Icon(icons.Line("paperclip")).Style(s.Size(15), s.Shrink(0), s.TextColor(theme.C.TextTertiary))
						ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(item.Name).Style(s.FontSize(13), s.TextColor(theme.C.TextPrimary), s.SingleLine(true), s.Ellipsis("…"))
							if item.Size > 0 {
								widgets.NumericTextStatic(formatBytes(item.Size), s.FontSize(11), s.TextColor(theme.C.TextTertiary))
							}
						})
						downloadIconButton(isDownloading, "下载附件", func() {
							if st.Actions.OnDownloadMoodleFile != nil {
								st.Actions.OnDownloadMoodleFile(item.URL, item.Name)
							}
						})
					})
				}
			})
		}
	})
}

func moodleAnnouncementsView(st *State) {
	filtered := func() []domain.Announcement {
		cid := st.MoodleSelectedCourseID.Get()
		src := st.Announcements.Get()
		out := make([]domain.Announcement, 0, len(src))
		for _, a := range src {
			if cid != 0 && a.CourseID != cid {
				continue
			}
			out = append(out, a)
		}
		sort.SliceStable(out, func(i, j int) bool {
			return out[i].Created > out[j].Created
		})
		return out
	}

	ui.Show(func() bool { return len(filtered()) == 0 }, func() {
		widgets.EmptyState(widgets.EmptyPage, "bell", "暂无公告", "")
	}, func() {
		ui.ScrollView().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(2, theme.ScrollbarSafeInset, 24, 0),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapItem)).Children(func() {
				ui.For(filtered, func(a domain.Announcement) string { return a.ID }, func(a domain.Announcement) {
					announcementCard(st, a)
				})
			})
		})
	})
}

func announcementCard(st *State, a domain.Announcement) {
	snippet := jwxt.CleanText(a.Message)
	dateStr := ""
	if a.Created > 0 {
		dateStr = time.UnixMilli(a.Created).Format("01-02 15:04")
	}

	open := func() {
		item := a
		if st.Actions.OnOpenInspector != nil {
			// Inspector header bar already displays item.Subject; omit duplicate subject line in body.
			st.Actions.OnOpenInspector(item.Subject, func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(4, 0, 16, 0)).Children(func() {
					if course := jwxt.CleanCourseName(item.CourseName); course != "" {
						ui.Text(course).Style(s.FontSize(12), s.TextColor(theme.C.TextTertiary))
					}
					if item.Author != "" || item.Created > 0 {
						ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
							if item.Author != "" {
								ui.Text(item.Author).Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary))
							}
							if item.Created > 0 {
								widgets.NumericTextStatic(time.UnixMilli(item.Created).Format("2006-01-02 15:04"), s.FontSize(12), s.TextColor(theme.C.TextTertiary))
							}
						})
					}
					if full := jwxt.CleanText(item.Message); full != "" {
						ui.Text(full).Style(s.FontSize(13.5), s.LineHeight(1.6), s.TextColor(theme.C.TextPrimary))
					}
				})
			})
		}
	}

	ui.Column().
		Role(ui.RoleButton).
		Focusable().
		Label(a.Subject).
		OnClick(open).
		Style(
			s.Width(s.Fill),
			s.Padding(14, 16),
			s.Gap(6),
			s.Radius(theme.RadiusLG),
			s.Background(theme.C.CardSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.C.CardStroke),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.C.GlassRow)),
			ui.Animate(motion.CardHover()),
		).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(jwxt.CleanCourseName(a.CourseName)).Style(s.FontSize(11.5), s.TextColor(theme.C.TextTertiary), s.SingleLine(true), s.Ellipsis("…"))
					ui.Text(a.Subject).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary), s.MaxLines(2), s.Ellipsis("…"))
				})
				if dateStr != "" {
					widgets.NumericTextStatic(dateStr, s.FontSize(11.5), s.TextColor(theme.C.TextMeta), s.Shrink(0))
				}
			})
			if snippet != "" {
				ui.Text(snippet).Style(s.FontSize(13), s.LineHeight(1.5), s.TextColor(theme.C.TextSecondary), s.MaxLines(2), s.Ellipsis("…"))
			}
			if a.Author != "" {
				ui.Text(a.Author).Style(s.FontSize(11.5), s.TextColor(theme.C.TextTertiary))
			}
		})
}

func moodleFilesView(st *State) {
	filtered := func() []domain.MoodleFile {
		cid := st.MoodleSelectedCourseID.Get()
		src := st.MoodleFiles.Get()
		out := make([]domain.MoodleFile, 0, len(src))
		for _, f := range src {
			if cid != 0 && f.CourseID != cid {
				continue
			}
			out = append(out, f)
		}
		return out
	}

	ui.Show(func() bool { return len(filtered()) == 0 }, func() {
		widgets.EmptyState(widgets.EmptyPage, "folder-open", "暂无课件", "")
	}, func() {
		ui.ScrollView().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(2, theme.ScrollbarSafeInset, 24, 0),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Radius(theme.RadiusLG),
				s.Background(theme.C.CardSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.C.CardStroke),
				s.Overflow(s.Clip),
			).Children(func() {
				ui.For(filtered, func(f domain.MoodleFile) string { return f.ID }, func(f domain.MoodleFile) {
					moodleFileRow(st, f)
				})
			})
		})
	})
}

func moodleFileRow(st *State, f domain.MoodleFile) {
	isDownloading := func() bool {
		cur := st.DownloadingID.Get()
		return cur != "" && (cur == f.ID || cur == f.FileURL)
	}
	sub := jwxt.CleanCourseName(f.CourseName)
	if f.Section != "" {
		if sub != "" {
			sub += " · " + f.Section
		} else {
			sub = f.Section
		}
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(11, 14),
		s.Gap(10),
		s.Align(s.Center),
		s.BorderWidth(s.Pad(0, 0, 1, 0)),
		s.BorderColor(theme.C.HairlineSoft),
		s.Hover(s.Background(theme.C.StackSurface1)),
		ui.Animate(motion.CardHover()),
	).Children(func() {
		ui.Icon(icons.Line("file-text")).Style(s.Size(16), s.Shrink(0), s.TextColor(theme.C.TextTertiary))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(f.FileName).Tooltip(f.FileName).Style(
				s.FontSize(13.5),
				s.FontWeight(s.Medium),
				s.TextColor(theme.C.TextPrimary),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
			if sub != "" {
				ui.Text(sub).Style(s.FontSize(11.5), s.TextColor(theme.C.TextTertiary), s.SingleLine(true), s.Ellipsis("…"))
			}
		})
		if f.Size > 0 {
			widgets.NumericTextStatic(formatBytes(f.Size), s.FontSize(11.5), s.TextColor(theme.C.TextMeta), s.Shrink(0))
		}
		downloadIconButton(isDownloading, "下载课件", func() {
			if st.Actions.OnDownloadMoodleFile != nil {
				st.Actions.OnDownloadMoodleFile(f.FileURL, f.FileName)
			}
		})
	})
}

func downloadIconButton(downloading func() bool, tooltip string, onClick func()) {
	btn := ui.Box().
		Role(ui.RoleButton).
		Focusable().
		Label(tooltip).
		Tooltip(tooltip).
		Disabled(downloading).
		OnClick(func() {
			if !downloading() && onClick != nil {
				onClick()
			}
		}).
		Style(
			s.Size(32),
			s.Shrink(0),
			s.Radius(theme.RadiusSM),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.TextColor(theme.C.TextSecondary),
			s.Hover(s.Background(theme.C.GlassControl), s.TextColor(theme.C.TextPrimary)),
			s.Disabled(s.Opacity(0.65), s.Cursor(s.CursorDefault)),
			ui.Animate(motion.ButtonTransition()),
		)

	btn.Children(func() {
		// Construct ui.Loop strictly inside active ui.Show branch so idle rows run zero frame loops.
		ui.Show(downloading, func() {
			spin := ui.Loop(640*time.Millisecond, ui.Linear)
			ui.Icon(icons.Line("loader")).Style(
				s.Size(16),
				ui.LivePose(func() s.Transform {
					return s.Transform{Rotate: 360 * spin.Get()}
				}),
			)
		}, func() {
			ui.Icon(icons.Line("download")).Style(s.Size(16))
		})
	})
}

func moodleQuizzesView(st *State) {
	filtered := func() []domain.Quiz {
		cid := st.MoodleSelectedCourseID.Get()
		src := st.Quizzes.Get()
		out := make([]domain.Quiz, 0, len(src))
		for _, q := range src {
			if cid != 0 && q.CourseID != cid {
				continue
			}
			out = append(out, q)
		}
		sort.SliceStable(out, func(i, j int) bool {
			ci, cj := out[i].CloseDate, out[j].CloseDate
			if ci <= 0 && cj <= 0 {
				return out[i].Name < out[j].Name
			}
			if ci <= 0 {
				return false
			}
			if cj <= 0 {
				return true
			}
			return ci < cj
		})
		return out
	}

	ui.Show(func() bool { return len(filtered()) == 0 }, func() {
		widgets.EmptyState(widgets.EmptyPage, "timer", "暂无测验", "")
	}, func() {
		ui.ScrollView().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Padding(2, theme.ScrollbarSafeInset, 24, 0),
		).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapItem)).Children(func() {
				ui.For(filtered, func(q domain.Quiz) string { return q.ID }, func(q domain.Quiz) {
					quizCard(st, q)
				})
			})
		})
	})
}

func quizCard(st *State, q domain.Quiz) {
	cleanCourse := jwxt.CleanCourseName(q.CourseName)
	statusIcon := "timer"
	statusColor := theme.C.TextTertiary
	statusTip := "测验"
	extra := ""
	if q.CloseDate > 0 {
		rem := time.Until(time.UnixMilli(q.CloseDate))
		if rem <= 0 {
			statusIcon = "circle-check"
			statusTip = "已截止"
			statusColor = theme.C.TextTertiary
		} else if rem <= moodleUrgentWindow {
			statusIcon = "flame"
			statusTip = "即将截止"
			statusColor = theme.C.UrgentAccent
			extra = formatRemainingCompact(rem)
		} else {
			extra = formatRemainingCompact(rem)
		}
	}

	window := "时间未设"
	if q.OpenDate > 0 && q.CloseDate > 0 {
		window = time.UnixMilli(q.OpenDate).Format("01-02 15:04") + " – " + time.UnixMilli(q.CloseDate).Format("01-02 15:04")
	} else if q.CloseDate > 0 {
		window = time.UnixMilli(q.CloseDate).Format("01-02 15:04")
	} else if q.OpenDate > 0 {
		window = time.UnixMilli(q.OpenDate).Format("01-02 15:04")
	}

	openDetail := func() {
		item := q
		if st.Actions.OnOpenInspector != nil {
			st.Actions.OnOpenInspector(item.Name, func() {
				quizInspector(item)
			})
		}
	}

	ui.Column().
		Role(ui.RoleButton).
		Focusable().
		Label(q.Name).
		OnClick(openDetail).
		Style(
			s.Width(s.Fill),
			s.Padding(14, 16),
			s.Gap(8),
			s.Radius(theme.RadiusLG),
			s.Background(theme.C.CardSurface),
			s.BorderWidth(1),
			s.BorderColor(theme.C.CardStroke),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(theme.C.GlassRow)),
			s.Pressed(s.Y(1)),
			ui.Animate(motion.CardHover()),
		).
		Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					if cleanCourse != "" {
						ui.Text(cleanCourse).Style(s.FontSize(11.5), s.TextColor(theme.C.TextTertiary), s.SingleLine(true), s.Ellipsis("…"))
					}
					ui.Text(q.Name).Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary), s.MaxLines(2), s.Ellipsis("…"))
				})
				ui.Row().Tooltip(statusTip).Style(s.Align(s.Center), s.Gap(5), s.Shrink(0), s.TextColor(statusColor)).Children(func() {
					ui.Icon(icons.Line(statusIcon)).Style(s.Size(15))
					if extra != "" {
						widgets.NumericTextStatic(extra, s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(statusColor))
					}
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				widgets.NumericTextStatic(window, s.FontSize(12), s.TextColor(theme.C.TextMeta))
				ui.Icon(icons.Line("chevron-right")).Style(s.Size(15), s.TextColor(theme.C.TextTertiary))
			})
		})
}

func quizInspector(q domain.Quiz) {
	badgeKind := widgets.BadgeNeutral
	badgeIcon := "timer"
	badgeText := "测验"
	now := time.Now()
	switch {
	case q.CloseDate > 0 && now.UnixMilli() >= q.CloseDate:
		badgeKind = widgets.BadgeNeutral
		badgeIcon = "circle-check"
		badgeText = "已截止"
	case q.OpenDate > 0 && now.UnixMilli() < q.OpenDate:
		badgeKind = widgets.BadgeInk
		badgeIcon = "clock"
		badgeText = "未开始"
	case q.CloseDate > 0 && time.Until(time.UnixMilli(q.CloseDate)) <= moodleUrgentWindow:
		badgeKind = widgets.BadgeUrgent
		badgeIcon = "flame"
		badgeText = formatRemainingCompact(time.Until(time.UnixMilli(q.CloseDate)))
	case q.CloseDate > 0:
		badgeKind = widgets.BadgeSuccess
		badgeIcon = "timer"
		badgeText = "进行中"
	}

	openStr := "—"
	if q.OpenDate > 0 {
		openStr = time.UnixMilli(q.OpenDate).Format("2006-01-02 15:04")
	}
	closeStr := "—"
	if q.CloseDate > 0 {
		closeStr = time.UnixMilli(q.CloseDate).Format("2006-01-02 15:04")
	}

	// Inspector header bar already displays q.Name; omit duplicate title.
	ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapGroup), s.Padding(4, 0, 16, 0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Text(jwxt.CleanCourseName(q.CourseName)).Style(s.FontSize(12), s.TextColor(theme.C.TextTertiary), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
			widgets.StatusBadge(badgeText, badgeIcon, badgeKind)
		})

		widgets.CardStyled(s.Of(s.Padding(12, 14), s.Gap(10), s.Background(theme.C.StackSurface1)), func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("开始时间").Style(s.FontSize(12), s.TextColor(theme.C.TextTertiary))
				widgets.NumericTextStatic(openStr, s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary))
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.C.HairlineSoft))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text("截止时间").Style(s.FontSize(12), s.TextColor(theme.C.TextTertiary))
				widgets.NumericTextStatic(closeStr, s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary))
			})
			if q.CloseDate > 0 {
				if rem := time.Until(time.UnixMilli(q.CloseDate)); rem > 0 {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.C.HairlineSoft))
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("剩余时间").Style(s.FontSize(12), s.TextColor(theme.C.TextTertiary))
						remColor := theme.C.TextPrimary
						if rem <= moodleUrgentWindow {
							remColor = theme.C.UrgentAccent
						}
						widgets.NumericTextStatic(formatRemainingCompact(rem), s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(remColor))
					})
				}
			}
		})
	})
}

func formatRemainingCompact(d time.Duration) string {
	if d <= 0 {
		return "已截止"
	}
	totalHours := int(d.Hours())
	if totalHours >= 24 {
		days := totalHours / 24
		hours := totalHours % 24
		if hours > 0 {
			return fmt.Sprintf("%d天%dh", days, hours)
		}
		return fmt.Sprintf("%d天", days)
	}
	if totalHours >= 1 {
		return fmt.Sprintf("%dh", totalHours)
	}
	mins := max(1, int(d.Minutes()))
	return fmt.Sprintf("%dm", mins)
}

func formatBytes(n int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
	)
	switch {
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.0f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
