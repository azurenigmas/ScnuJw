package pages

import (
	"fmt"
	"sort"
	"strings"

	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/widgets"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ToolsPage renders the consolidated 5-module academic tools view:
// Academic Progress / Certificates / Textbooks / Inbox / Course Evaluation.
// All signals and watchers are hoisted to ToolsPage scope (zero leaks inside ui.Dynamic).
func ToolsPage(st *State) {
	if st == nil {
		return
	}

	unreadMsgs := func() int {
		n := 0
		for _, m := range st.Messages.Get() {
			if !m.Read && m.SeenAt == 0 {
				n++
			}
		}
		return n
	}

	expandedNodes := ui.NewSignalFunc(map[string]bool{}, nil)
	evalConfirmOpen := ui.NewSignal(false)

	// Hoisted textbook term selector signal & watchers (zero allocation/leak inside ui.Dynamic).
	textbookTermKey := ui.NewSignal(jwxt.TermKey(st.SelectedTerm.Peek()))
	ui.Watch(st.SelectedTerm.Get, func(t, _ domain.Term) {
		k := jwxt.TermKey(t)
		if textbookTermKey.Peek() != k {
			textbookTermKey.Set(k)
		}
	})
	ui.Watch(textbookTermKey.Get, func(k, prev string) {
		if k == prev || k == "" {
			return
		}
		for _, t := range st.Terms.Peek() {
			if jwxt.TermKey(t) == k {
				if t != st.SelectedTerm.Peek() {
					st.SelectedTerm.Set(t)
				}
				if st.Actions.OnRefreshTextbooks != nil {
					st.Actions.OnRefreshTextbooks(t)
				}
				return
			}
		}
	})

	// Hoisted evaluation comment signal & watchers (zero leak inside ui.Dynamic).
	initComment := ""
	if f := st.EvalForm.Peek(); f != nil {
		initComment = f.Comment
	}
	evalCommentSig := ui.NewSignal(initComment)
	ui.Watch(st.EvalForm.Get, func(f, _ *domain.EvalForm) {
		want := ""
		if f != nil {
			want = f.Comment
		}
		if evalCommentSig.Peek() != want {
			evalCommentSig.Set(want)
		}
	})
	ui.Watch(evalCommentSig.Get, func(val, prev string) {
		if val == prev {
			return
		}
		cur := st.EvalForm.Peek()
		if cur == nil || cur.Comment == val {
			return
		}
		cp := *cur
		cp.Indicators = append([]domain.EvalIndicator(nil), cur.Indicators...)
		cp.Comment = val
		st.EvalForm.Set(&cp)
	})

	// Cache-first lazy loading on mount.
	if st.Actions.OnEnsureToolsTabLoaded != nil {
		st.Actions.OnEnsureToolsTabLoaded(st.ToolsTab.Peek())
	}

	// Cache-first lazy loading + settings persistence on tab switch.
	ui.Watch(st.ToolsTab.Get, func(tab, prev int) {
		if tab == prev {
			return
		}
		if st.Actions.OnEnsureToolsTabLoaded != nil {
			st.Actions.OnEnsureToolsTabLoaded(tab)
		}
		if st.Actions.OnUpdateSettings != nil {
			st.Actions.OnUpdateSettings(func(cfg *domain.Settings) {
				cfg.ToolsTab = tab
			})
		}
	})

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr {
			if st.CompactVertical.Get() {
				return s.Padding(8, 12, 0, 12)
			}
			return s.Padding(theme.PadPage-4, theme.PadPage, 0, theme.PadPage)
		}),
		s.Gap(12),
	).Children(func() {
		// Top strip: 5 clearly readable labeled tabs (TopBar handles global refresh).
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Shrink(0)).Children(func() {
			widgets.IconTabs(st.ToolsTab, "教务工具", []widgets.IconTabItem{
				{ID: "academic", Icon: "graduation-cap", Label: "学业", Tooltip: "学业进度", ShowLabel: true},
				{ID: "cert", Icon: "certificate", Label: "证明", Tooltip: "电子证明", ShowLabel: true},
				{ID: "textbook", Icon: "book-text", Label: "教材", Tooltip: "教材信息", ShowLabel: true},
				{ID: "inbox", Icon: "inbox", Label: "消息", Tooltip: "收件箱", ShowLabel: true, BadgeCount: unreadMsgs},
				{ID: "eval", Icon: "star", Label: "评教", Tooltip: "教学评价", ShowLabel: true},
			})
		})

		ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Dynamic(func() {
				switch st.ToolsTab.Get() {
				case 0:
					renderAcademicTab(st, expandedNodes)
				case 1:
					renderCertTab(st)
				case 2:
					renderTextbookTab(st, textbookTermKey)
				case 3:
					renderInboxTab(st)
				case 4:
					renderEvalTab(st, evalCommentSig, evalConfirmOpen)
				default:
					renderAcademicTab(st, expandedNodes)
				}
			})
		})
	})

	// Confirm dialog for irreversible course evaluation submission.
	ui.AlertDialog(
		evalConfirmOpen,
		"确认提交评教",
		"提交后通常无法再修改评价内容，确认提交当前课程评教？",
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{
			Label: "提交",
			OnClick: func() {
				course := st.SelectedEvalCourse.Peek()
				form := st.EvalForm.Peek()
				if course != nil && form != nil && st.Actions.OnSubmitEvalForm != nil {
					st.Actions.OnSubmitEvalForm(*course, *form)
				}
			},
		},
	)
}

// ---------------------------------------------------------------- Tab 0: 学业进度

func renderAcademicTab(st *State, expanded *ui.Signal[map[string]bool]) {
	ov := st.AcademicOverview.Get()
	nodes := st.CurriculumNodes.Get()
	courses := st.CurriculumCourses.Get()
	loading := st.AcademicLoading.Get()
	errText := st.AcademicError.Get()

	if errText != "" {
		toolsErrorCard(errText, st.Actions.OnRefreshAcademic)
	}

	if loading && ov == nil {
		widgets.SkeletonCard(4)
		return
	}

	if ov == nil && len(nodes) == 0 {
		widgets.EmptyState(widgets.EmptyPage, "graduation-cap", "暂无学业进度", "")
		return
	}

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, theme.ScrollbarSafeInset, 24, 0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapGroup)).Children(func() {
			if ov != nil {
				ratio := 0.0
				if ov.RequiredCredits > 0 {
					ratio = ov.EarnedCredits / ov.RequiredCredits
					if ratio > 1 {
						ratio = 1
					}
				}
				widgets.Card(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.GapGroup)).Children(func() {
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Text("总学分").Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary))
							ui.Row().Style(s.Align(s.End), s.Gap(4)).Children(func() {
								widgets.NumericTextStatic(fmt.Sprintf("%.1f", ov.EarnedCredits), s.FontSize(26), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
								widgets.NumericTextStatic(fmt.Sprintf("/ %.1f", ov.RequiredCredits), s.FontSize(13), s.TextColor(theme.C.TextTertiary), s.MarginBottom(4))
							})
						})
						ui.Spacer()
						ui.Column().Style(s.Align(s.End), s.Gap(2)).Children(func() {
							ui.Text("GPA").Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary))
							gpaText := ov.GPA
							if strings.TrimSpace(gpaText) == "" {
								gpaText = "—"
							}
							widgets.NumericTextStatic(gpaText, s.FontSize(26), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
						})
					})

					ui.ProgressBar(ratio).Style(s.Width(s.Fill), s.Height(8), s.Radius(4), s.TextColor(theme.C.Ink), s.Background(theme.C.StackSurface2))

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(theme.GapItem), s.Wrap(true), s.AlignContent(s.Center)).Children(func() {
						metricChip("计划", fmt.Sprintf("%d", ov.PlannedCount))
						metricChip("已修", fmt.Sprintf("%d", ov.PassedCount))
						metricChip("在修", fmt.Sprintf("%d", ov.InProgressCount))
						metricChip("未过", fmt.Sprintf("%d", ov.FailedCount))
						metricChip("未修", fmt.Sprintf("%d", ov.NotTakenCount))
						if ov.StatTime != "" {
							ui.Spacer()
							widgets.NumericTextStatic(ov.StatTime, s.FontSize(11.5), s.TextColor(theme.C.TextTertiary))
						}
					})
				})
			}

			if len(nodes) > 0 {
				// Build parent->children and node->courses maps.
				childrenMap := make(map[string][]domain.CurriculumNode)
				nodeExists := make(map[string]bool, len(nodes))
				for _, n := range nodes {
					nodeExists[n.ID] = true
				}
				for _, n := range nodes {
					pid := n.ParentID
					if pid != "" && !nodeExists[pid] {
						pid = ""
					}
					childrenMap[pid] = append(childrenMap[pid], n)
				}
				for pid := range childrenMap {
					sort.SliceStable(childrenMap[pid], func(i, j int) bool {
						return childrenMap[pid][i].SortIndex < childrenMap[pid][j].SortIndex
					})
				}

				courseMap := make(map[string][]domain.CurriculumCourse)
				for _, c := range courses {
					courseMap[c.NodeID] = append(courseMap[c.NodeID], c)
				}
				for nid := range courseMap {
					sort.SliceStable(courseMap[nid], func(i, j int) bool {
						return courseMap[nid][i].SortIndex < courseMap[nid][j].SortIndex
					})
				}

				ui.Dynamic(func() {
					exp := expanded.Get()
					widgets.Card(func() {
						ui.Text("培养方案").Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
						ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
							var renderNode func(n domain.CurriculumNode, depth int)
							renderNode = func(n domain.CurriculumNode, depth int) {
								kids := childrenMap[n.ID]
								leafCourses := courseMap[n.ID]
								hasKids := len(kids) > 0 || len(leafCourses) > 0

								// Default top-level nodes expanded if user has not toggled yet.
								isOpen, ok := exp[n.ID]
								if !ok && depth == 0 {
									isOpen = true
								}

								row := ui.Row().
									Role(ui.RoleButton).
									Focusable().
									Label(n.Name).
									Style(
										s.Width(s.Fill),
										s.Align(s.Center),
										s.Gap(6),
										s.Padding(7, 8, 7, float32(8+depth*18)),
										s.Radius(theme.RadiusSM),
										s.Cursor(s.CursorPointer),
										s.Hover(s.Background(theme.C.StackSurface1)),
										ui.Animate(motion.CardHover()),
									)
								if hasKids {
									nodeID := n.ID
									curOpen := isOpen
									row.OnClick(func() {
										next := make(map[string]bool, len(expanded.Peek())+1)
										for k, v := range expanded.Peek() {
											next[k] = v
										}
										next[nodeID] = !curOpen
										expanded.Set(next)
									})
								}
								row.Children(func() {
									if hasKids {
										ico := "chevron-right"
										if isOpen {
											ico = "chevron-down"
										}
										ui.Icon(icons.Line(ico)).Style(s.Size(14), s.TextColor(theme.C.TextTertiary))
									} else {
										ui.Box().Style(s.Size(14))
									}

									statusIcon := "circle-alert"
									statusColor := theme.C.TextTertiary
									if n.Satisfied {
										statusIcon = "circle-check"
										statusColor = theme.C.Success
									}
									ui.Icon(icons.Line(statusIcon)).Style(s.Size(14), s.TextColor(statusColor))

									ui.Text(n.Name).Style(
										s.FontSize(13),
										s.FontWeight(s.Medium),
										s.TextColor(theme.C.TextPrimary),
										s.Grow(1),
										s.MinWidth(0),
										s.SingleLine(true),
										s.Ellipsis("…"),
									)

									if n.RequiredCredits > 0 || n.EarnedCredits > 0 {
										widgets.NumericTextStatic(
											fmt.Sprintf("%.1f / %.1f", n.EarnedCredits, n.RequiredCredits),
											s.FontSize(12),
											s.TextColor(theme.C.TextSecondary),
										)
									}
									if n.CourseTotal > 0 {
										widgets.NumericTextStatic(
											fmt.Sprintf("%d/%d", n.CoursePassed, n.CourseTotal),
											s.FontSize(11.5),
											s.TextColor(theme.C.TextTertiary),
											s.MinWidth(38),
											s.TextAlign(s.End),
										)
									}
								})

								if isOpen {
									for _, child := range kids {
										renderNode(child, depth+1)
									}
									for _, lc := range leafCourses {
										renderCurriculumCourseRow(lc, depth+1)
									}
								}
							}

							for _, root := range childrenMap[""] {
								renderNode(root, 0)
							}
						})
					})
				})
			}
		})
	})
}

func renderCurriculumCourseRow(c domain.CurriculumCourse, depth int) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(8),
		s.Padding(5, 8, 5, float32(28+depth*18)),
		s.BorderWidth(s.Pad(0, 0, 1, 0)),
		s.BorderColor(theme.C.HairlineSoft),
	).Children(func() {
		ui.Text(c.Name).Style(
			s.FontSize(12.5),
			s.TextColor(theme.C.TextPrimary),
			s.Grow(1),
			s.MinWidth(0),
			s.SingleLine(true),
			s.Ellipsis("…"),
		)
		if c.Credit != "" {
			widgets.NumericTextStatic(c.Credit+" 学分", s.FontSize(11.5), s.TextColor(theme.C.TextTertiary))
		}
		if c.BestScore != "" {
			widgets.NumericTextStatic(c.BestScore, s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary), s.MinWidth(36), s.TextAlign(s.End))
		}
		kind := widgets.BadgeNeutral
		if strings.Contains(c.Status, "已修") {
			kind = widgets.BadgeSuccess
		} else if strings.Contains(c.Status, "未过") {
			kind = widgets.BadgeDanger
		}
		if c.Status != "" {
			widgets.StatusBadge(c.Status, "", kind)
		}
	})
}

// ---------------------------------------------------------------- Tab 1: 电子证明 (只读)

func renderCertTab(st *State) {
	printDocs := st.PrintDocs.Get()
	certTypes := st.CertTypes.Get()
	records := st.CertRecords.Get()
	loading := st.CertLoading.Get()
	errText := st.CertError.Get()

	if errText != "" {
		toolsErrorCard(errText, st.Actions.OnRefreshCert)
	}
	if loading && len(printDocs) == 0 && len(certTypes) == 0 && len(records) == 0 {
		widgets.SkeletonCard(4)
		return
	}
	if len(printDocs) == 0 && len(certTypes) == 0 && len(records) == 0 {
		widgets.EmptyState(widgets.EmptyPage, "certificate", "暂无电子证明", "")
		return
	}

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, theme.ScrollbarSafeInset, 24, 0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapGroup)).Children(func() {
			if len(printDocs) > 0 {
				widgets.Card(func() {
					ui.Text("成绩单与在读证明").Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
					ui.Column().Style(s.Width(s.Fill)).Children(func() {
						for _, doc := range printDocs {
							d := doc
							ui.Row().Style(
								s.Width(s.Fill),
								s.Align(s.Center),
								s.Gap(10),
								s.Padding(8, 4),
								s.BorderWidth(s.Pad(0, 0, 1, 0)),
								s.BorderColor(theme.C.HairlineSoft),
							).Children(func() {
								ui.Icon(icons.Line("file-text")).Style(s.Size(15), s.TextColor(theme.C.TextSecondary))
								ui.Text(d.Title).Style(s.FontSize(13), s.TextColor(theme.C.TextPrimary), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
								widgets.IconButton("eye", "预览 "+d.Title, func() {
									if st.Actions.OnPreviewPrintDoc != nil {
										st.Actions.OnPreviewPrintDoc(d)
									}
								})
							})
						}
					})
				})
			}

			if len(certTypes) > 0 {
				widgets.Card(func() {
					ui.Text("可查看证明").Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
					ui.Column().Style(s.Width(s.Fill)).Children(func() {
						for _, ct := range certTypes {
							item := ct
							ui.Row().Style(
								s.Width(s.Fill),
								s.Align(s.Center),
								s.Gap(10),
								s.Padding(8, 4),
								s.BorderWidth(s.Pad(0, 0, 1, 0)),
								s.BorderColor(theme.C.HairlineSoft),
							).Children(func() {
								ui.Icon(icons.Line("certificate")).Style(s.Size(15), s.TextColor(theme.C.TextSecondary))
								ui.Text(item.Title).Style(s.FontSize(13), s.TextColor(theme.C.TextPrimary), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
								widgets.IconButton("eye", "预览 "+item.Title, func() {
									if st.Actions.OnPreviewCert != nil {
										st.Actions.OnPreviewCert(item.DocNo)
									}
								})
							})
						}
					})
				})
			}

			if len(records) > 0 {
				widgets.Card(func() {
					ui.Text("申请记录").Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
					ui.Column().Style(s.Width(s.Fill)).Children(func() {
						for _, rec := range records {
							r := rec
							ui.Row().Style(
								s.Width(s.Fill),
								s.Align(s.Center),
								s.Gap(10),
								s.Padding(8, 4),
								s.BorderWidth(s.Pad(0, 0, 1, 0)),
								s.BorderColor(theme.C.HairlineSoft),
							).Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
									ui.Text(r.Title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary), s.SingleLine(true), s.Ellipsis("…"))
									if r.CreateTime != "" {
										widgets.NumericTextStatic(r.CreateTime, s.FontSize(11.5), s.TextColor(theme.C.TextTertiary))
									}
								})
								if r.Status != "" {
									widgets.StatusBadge(r.Status, "", widgets.BadgeNeutral)
								}
								widgets.IconButton("download", "下载 "+r.Title, func() {
									if st.Actions.OnDownloadCert != nil {
										st.Actions.OnDownloadCert(r)
									}
								})
							})
						}
					})
				})
			}
		})
	})
}

// ---------------------------------------------------------------- Tab 2: 教材信息

func renderTextbookTab(st *State, textbookTermKey *ui.Signal[string]) {
	terms := st.Terms.Get()
	books := st.Textbooks.Get()
	loading := st.TextbookLoading.Get()
	compact := st.CompactVertical.Get()

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(theme.GapGroup)).Children(func() {
		if len(terms) > 0 {
			termKeys := make([]string, len(terms))
			termMap := make(map[string]domain.Term, len(terms))
			for i, t := range terms {
				k := jwxt.TermKey(t)
				termKeys[i] = k
				termMap[k] = t
			}
			ui.Row().Style(s.Align(s.Center), s.Gap(theme.GapItem), s.Shrink(0)).Children(func() {
				ui.SelectNamed(textbookTermKey, termKeys, func(k string) string {
					if t, ok := termMap[k]; ok {
						if compact {
							return jwxt.TermShortLabel(t)
						}
						return jwxt.TermFullLabel(t)
					}
					if cur := st.SelectedTerm.Peek(); cur.XNM != "" {
						if compact {
							return jwxt.TermShortLabel(cur)
						}
						return jwxt.TermFullLabel(cur)
					}
					return "选择学期"
				}).Label("学期").Style(
					s.Height(34),
					s.FontSize(13),
					s.Radius(theme.RadiusSM),
					s.Background(theme.C.CardSurface),
					s.BorderColor(theme.C.ChipBorder),
					theme.Tabular(),
				)
			})
		}

		if loading && len(books) == 0 {
			widgets.SkeletonCard(3)
			return
		}
		if len(books) == 0 {
			ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				widgets.EmptyState(widgets.EmptyPage, "book-text", "暂无教材信息", "")
			})
			return
		}

		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(0, theme.ScrollbarSafeInset, 24, 0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapItem)).Children(func() {
				for _, b := range books {
					bk := b
					widgets.Card(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(bk.BookName).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary), s.Grow(1), s.MinWidth(0))
							if bk.Edition != "" {
								widgets.StatusBadge(bk.Edition, "", widgets.BadgeNeutral)
							}
						})
						if bk.CourseName != "" {
							ui.Text(jwxt.CleanCourseName(bk.CourseName)).Style(s.FontSize(12.5), s.TextColor(theme.C.TextSecondary))
						}
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(16), s.Wrap(true), s.AlignContent(s.Center)).Children(func() {
							metaPair("作者", bk.Author)
							metaPair("出版社", bk.Publisher)
							if bk.ISBN != "" {
								ui.Column().Style(s.Gap(1)).Children(func() {
									ui.Text("ISBN").Style(s.FontSize(11), s.TextColor(theme.C.TextTertiary))
									widgets.NumericTextStatic(bk.ISBN, s.FontSize(12), s.TextColor(theme.C.TextSecondary))
								})
							}
						})
					})
				}
			})
		})
	})
}

// ---------------------------------------------------------------- Tab 3: 收件箱

func renderInboxTab(st *State) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(theme.GapGroup)).Children(func() {
		widgets.IconSegmented(st.InboxTab, "消息分类", []widgets.IconTabItem{
			{ID: "unread", Icon: "inbox", Label: "待阅", ShowLabel: true, BadgeDot: func() bool {
				for _, m := range st.Messages.Get() {
					if !m.Read && m.SeenAt == 0 {
						return true
					}
				}
				return false
			}},
			{ID: "read", Icon: "circle-check", Label: "已阅", ShowLabel: true},
			{ID: "filtered", Icon: "circle-alert", Label: "选课筛选", ShowLabel: true},
		})

		ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Dynamic(func() {
				tab := st.InboxTab.Get()
				if tab == 2 {
					items := st.FilteredCourses.Get()
					if len(items) == 0 {
						widgets.EmptyState(widgets.EmptyPage, "circle-check", "暂无选课筛选记录", "")
						return
					}
					ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, theme.ScrollbarSafeInset, 24, 0)).Children(func() {
						widgets.Card(func() {
							for _, fc := range items {
								item := fc
								ui.Row().
									Role(ui.RoleButton).
									Focusable().
									Label(item.Name).
									Style(
										s.Width(s.Fill),
										s.Align(s.Center),
										s.Gap(10),
										s.Padding(10, 6),
										s.BorderWidth(s.Pad(0, 0, 1, 0)),
										s.BorderColor(theme.C.HairlineSoft),
										s.Cursor(s.CursorPointer),
										s.Hover(s.Background(theme.C.StackSurface1)),
									).
									OnClick(func() {
										if item.SeenAt == 0 && st.Actions.OnMarkFilteredSeen != nil {
											st.Actions.OnMarkFilteredSeen(item.ID)
										}
									}).
									Children(func() {
										if item.SeenAt == 0 {
											widgets.DotBadge(theme.C.UrgentAccent, 7)
										} else {
											ui.Box().Style(s.Size(7))
										}
										ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
											ui.Text(item.Name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary), s.SingleLine(true), s.Ellipsis("…"))
											sub := strings.TrimSpace(strings.Join(nonEmpty(item.Teacher, item.Time, item.Place), " · "))
											if sub != "" {
												ui.Text(sub).Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary))
											}
										})
										if item.Mode != "" {
											widgets.StatusBadge(item.Mode, "", widgets.BadgeNeutral)
										}
									})
							}
						})
					})
					return
				}

				wantRead := tab == 1
				var filtered []domain.JwxtMessage
				for _, m := range st.Messages.Get() {
					isRead := m.Read || m.SeenAt > 0
					if isRead == wantRead {
						filtered = append(filtered, m)
					}
				}
				if len(filtered) == 0 {
					title := "已全部看完"
					if wantRead {
						title = "暂无已阅消息"
					}
					widgets.EmptyState(widgets.EmptyPage, "inbox", title, "")
					return
				}

				ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0, theme.ScrollbarSafeInset, 24, 0)).Children(func() {
					widgets.Card(func() {
						for _, msg := range filtered {
							m := msg
							isUnread := !m.Read && m.SeenAt == 0
							ui.Column().
								Role(ui.RoleButton).
								Focusable().
								Label(m.Title).
								Style(
									s.Width(s.Fill),
									s.Gap(4),
									s.Padding(10, 6),
									s.BorderWidth(s.Pad(0, 0, 1, 0)),
									s.BorderColor(theme.C.HairlineSoft),
									s.Cursor(s.CursorPointer),
									s.Hover(s.Background(theme.C.StackSurface1)),
								).
								OnClick(func() {
									if isUnread && st.Actions.OnMarkMessageSeen != nil {
										st.Actions.OnMarkMessageSeen(m.ID)
									}
								}).
								Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
										if isUnread {
											widgets.DotBadge(theme.C.UrgentAccent, 7)
										}
										ui.Text(m.Title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
										if m.CreatedAt != "" {
											widgets.NumericTextStatic(m.CreatedAt, s.FontSize(11.5), s.TextColor(theme.C.TextTertiary))
										}
									})
									if m.Content != "" {
										ui.Text(m.Content).Style(s.FontSize(12.5), s.TextColor(theme.C.TextSecondary))
									}
								})
						}
					})
				})
			})
		})
	})
}

// ---------------------------------------------------------------- Tab 4: 评教

func renderEvalTab(st *State, evalCommentSig *ui.Signal[string], confirmOpen *ui.Signal[bool]) {
	courses := st.EvalCourses.Get()
	stats := st.EvalStats.Get()
	selCourse := st.SelectedEvalCourse.Get()
	form := st.EvalForm.Get()
	loading := st.EvalLoading.Get()
	errText := st.EvalError.Get()

	if errText != "" {
		toolsErrorCard(errText, st.Actions.OnRefreshEval)
	}
	if loading && len(courses) == 0 {
		widgets.SkeletonCard(4)
		return
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(theme.GapGroup)).Children(func() {
		// Stats strip.
		ui.Row().Style(s.Width(s.Fill), s.Gap(theme.GapItem), s.Shrink(0)).Children(func() {
			statTile("未评", stats.Pending, theme.C.UrgentAccent)
			statTile("已保存", stats.Saved, theme.C.TextPrimary)
			statTile("已提交", stats.Submitted, theme.C.Success)
		})

		if len(courses) == 0 {
			ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
				widgets.EmptyState(widgets.EmptyPage, "star", "暂无评教课程", "")
			})
			return
		}

		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(0, theme.ScrollbarSafeInset, 24, 0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapGroup)).Children(func() {
				widgets.Card(func() {
					for _, ec := range courses {
						c := ec
						isSel := selCourse != nil && selCourse.Key() == c.Key()
						rowBg := s.Transparent
						if isSel {
							rowBg = theme.C.StackSurface1
						}
						ui.Row().
							Role(ui.RoleButton).
							Focusable().
							Label(c.CourseName).
							Style(
								s.Width(s.Fill),
								s.Align(s.Center),
								s.Gap(10),
								s.Padding(9, 8),
								s.Radius(theme.RadiusSM),
								s.Background(rowBg),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(theme.C.StackSurface1)),
								ui.Animate(motion.CardHover()),
							).
							OnClick(func() {
								st.SelectedEvalCourse.Set(&c)
								if st.Actions.OnOpenEvalForm != nil {
									st.Actions.OnOpenEvalForm(c)
								}
							}).
							Children(func() {
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
									ui.Text(c.CourseName).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary), s.SingleLine(true), s.Ellipsis("…"))
									if c.Teacher != "" {
										ui.Text(c.Teacher).Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary))
									}
								})
								kind := widgets.BadgeNeutral
								label := c.StatusText
								if c.Submitted() {
									kind = widgets.BadgeSuccess
									if label == "" {
										label = "已提交"
									}
								} else if c.Tjzt == "0" {
									kind = widgets.BadgeInk
									if label == "" {
										label = "已保存"
									}
								} else if label == "" {
									kind = widgets.BadgeUrgent
									label = "未评"
								}
								widgets.StatusBadge(label, "", kind)
								ui.Icon(icons.Line("chevron-right")).Style(s.Size(14), s.TextColor(theme.C.TextTertiary))
							})
					}
				})

				// Active evaluation form editor (uses hoisted evalCommentSig; zero signals/watchers created here).
				if selCourse != nil && form != nil {
					renderEvalFormCard(st, *selCourse, form, evalCommentSig, confirmOpen)
				}
			})
		})
	})
}

func renderEvalFormCard(st *State, course domain.EvalCourse, form *domain.EvalForm, commentSig *ui.Signal[string], confirmOpen *ui.Signal[bool]) {
	updateIndicator := func(idx int, optID string) {
		cur := st.EvalForm.Peek()
		if cur == nil || idx < 0 || idx >= len(cur.Indicators) || cur.Indicators[idx].Selected == optID {
			return
		}
		cp := *cur
		cp.Indicators = append([]domain.EvalIndicator(nil), cur.Indicators...)
		cp.Indicators[idx].Selected = optID
		st.EvalForm.Set(&cp)
	}

	formTitle := strings.TrimSpace(form.Pjmbmc)
	if formTitle == "" {
		formTitle = "评价表单"
	}

	widgets.Card(func() {
		// Selected course row above already displays course.CourseName; show form title & teacher only.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(formTitle).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
				if course.Teacher != "" {
					ui.Text(course.Teacher).Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary))
				}
			})
			widgets.IconButton("x", "关闭评教表单", func() {
				st.SelectedEvalCourse.Set(nil)
				st.EvalForm.Set(nil)
			})
		})

		for i, ind := range form.Indicators {
			idx := i
			indicator := ind
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(8, 0), s.BorderWidth(s.Pad(0, 0, 1, 0)), s.BorderColor(theme.C.HairlineSoft)).Children(func() {
				ui.Text(indicator.Title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary))
				if len(indicator.Options) > 0 {
					ui.Row().
						Label(indicator.Title).
						Style(
							s.Wrap(true),
							s.AlignContent(s.Center),
							s.Padding(3),
							s.Gap(2),
							s.Radius(theme.RadiusMD),
							s.Background(theme.C.ControlTrack),
							s.AlignSelf(s.Start),
						).
						Children(func() {
							for _, opt := range indicator.Options {
								o := opt
								selected := o.ID == indicator.Selected
								optBg := s.Transparent
								optFg := theme.C.TextSecondary
								if selected {
									optBg = theme.C.CardSurface
									optFg = theme.C.TextPrimary
								}
								ui.Box().
									Role(ui.RoleButton).
									Focusable().
									Label(o.Label).
									OnClick(func() {
										updateIndicator(idx, o.ID)
									}).
									Style(
										s.Height(28),
										s.Padding(0, 10),
										s.Radius(theme.RadiusSM),
										s.Align(s.Center),
										s.Justify(s.Center),
										s.Cursor(s.CursorPointer),
										s.Background(optBg),
										s.TextColor(optFg),
										s.Hover(s.TextColor(theme.C.TextPrimary)),
										ui.Animate(motion.PillSlide()),
									).
									Children(func() {
										ui.Text(o.Label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
									})
							}
						})
				}
			})
		}

		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.MarginTop(4)).Children(func() {
			ui.Text("评语").Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(theme.C.TextSecondary))
			ui.TextArea(commentSig).
				Placeholder("选填").
				Label("评语").
				Style(s.Width(s.Fill), s.MinHeight(72))
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.MarginTop(6)).Children(func() {
			widgets.Button("保存", widgets.ButtonOptions{
				Variant: widgets.VariantSecondary,
				Size:    widgets.SizeSM,
				Icon:    "check",
			}, func() {
				if cur := st.EvalForm.Peek(); cur != nil && st.Actions.OnSaveEvalForm != nil {
					st.Actions.OnSaveEvalForm(course, *cur)
				}
			})
			widgets.Button("提交", widgets.ButtonOptions{
				Variant:  widgets.VariantPrimary,
				Size:     widgets.SizeSM,
				Icon:     "circle-check",
				Disabled: func() bool { return course.Submitted() },
			}, func() {
				confirmOpen.Set(true)
			})
		})
	})
}

// ---------------------------------------------------------------- Helpers

func toolsErrorCard(msg string, onRetry func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(12, 14),
		s.Gap(10),
		s.Align(s.Center),
		s.Radius(theme.RadiusMD),
		s.Background(theme.C.Danger.Alpha(0.10)),
		s.BorderWidth(1),
		s.BorderColor(theme.C.Danger.Alpha(0.24)),
	).Children(func() {
		ui.Icon(icons.Line("triangle-alert")).Style(s.Size(16), s.TextColor(theme.C.Danger))
		ui.Text(msg).Style(s.FontSize(12.5), s.TextColor(theme.C.Danger), s.Grow(1))
		if onRetry != nil {
			widgets.Button("重试", widgets.ButtonOptions{Variant: widgets.VariantSecondary, Size: widgets.SizeSM}, onRetry)
		}
	})
}

func metricChip(label, value string) {
	ui.Row().Style(
		s.Align(s.Center),
		s.Gap(5),
		s.Padding(3, 9),
		s.Radius(theme.RadiusSM),
		s.Background(theme.C.StackSurface1),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(11.5), s.TextColor(theme.C.TextTertiary))
		widgets.NumericTextStatic(value, s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
	})
}

func statTile(label string, value int, accent s.Color) {
	ui.Column().Style(
		s.Grow(1),
		s.Padding(12, 16),
		s.Gap(2),
		s.Radius(theme.RadiusLG),
		s.Background(theme.C.CardSurface),
		s.BorderWidth(1),
		s.BorderColor(theme.C.CardStroke),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary))
		widgets.NumericTextStatic(fmt.Sprintf("%d", value), s.FontSize(22), s.FontWeight(s.Semibold), s.TextColor(accent))
	})
}

func metaPair(label, value string) {
	if strings.TrimSpace(value) == "" {
		return
	}
	ui.Column().Style(s.Gap(1)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(theme.C.TextTertiary))
		ui.Text(value).Style(s.FontSize(12.5), s.TextColor(theme.C.TextSecondary))
	})
}

func nonEmpty(items ...string) []string {
	var out []string
	for _, it := range items {
		if strings.TrimSpace(it) != "" {
			out = append(out, strings.TrimSpace(it))
		}
	}
	return out
}
