package pages

import (
	"fmt"
	"strings"

	"github.com/azurenigmas/scnujw/desktop/internal/agentcfg"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin/moodlemcp"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/widgets"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// PluginsPage renders the value-first 5-section AI assistant integration center:
// 1. Hero card ("让 AI 帮我处理砺儒云") with status & step-1 binding CTA
// 2. Copyable scenario prompt gallery ("试试这样问 AI")
// 3. Auto-scanned grouped AI client connections ("连接我的 AI 工具")
// 4. Plain-language security permissions & Moodle connection ("安全权限与绑定")
// 5. Collapsed-by-default developer diagnostics & tool matrix ("高级选项与诊断")
func PluginsPage(st *State) {
	if st == nil {
		return
	}

	c := ui.Current()

	// Auto-scan local AI tools on mount so users never land on an empty prompt.
	if len(st.AgentStatuses.Peek()) == 0 && st.Actions.OnDetectAgents != nil {
		st.Actions.OnDetectAgents()
	}

	// Hoist all local signals and watchers to page scope (never inside ui.Dynamic).
	enabledSig := ui.NewSignal(st.PluginEnabled.Peek())
	roseState := ui.NewSignal(mapPluginAgentState(st.PluginStatus.Peek().State))
	hoveredHero := ui.NewSignal(false)
	showUninstalled := ui.NewSignal(false)
	advancedOpen := ui.NewSignal(false)

	writeModes := []string{moodlemcp.WriteModeReadOnly, moodlemcp.WriteModeConfirm, moodlemcp.WriteModeAllow}
	transports := []string{"stdio", "http"}

	initCfg := st.PluginConfig.Peek()
	writeIdx := ui.NewSignal(indexOf(writeModes, pluginStringCfg(initCfg, "write_mode", moodlemcp.WriteModeReadOnly), 0))
	transIdx := ui.NewSignal(indexOf(transports, pluginStringCfg(initCfg, "transport", "stdio"), 0))
	dryRunSig := ui.NewSignal(pluginBoolCfg(initCfg, "dry_run_default", true))

	ui.Watch(st.PluginEnabled.Get, func(v, _ bool) {
		if enabledSig.Peek() != v {
			enabledSig.Set(v)
		}
	})
	ui.Watch(enabledSig.Get, func(v, prev bool) {
		if v == prev || v == st.PluginEnabled.Peek() {
			return
		}
		st.PluginEnabled.Set(v)
		if st.Actions.OnTogglePlugin != nil {
			st.Actions.OnTogglePlugin(moodlemcp.PluginID, v)
		}
	})
	ui.Watch(func() plugin.State { return st.PluginStatus.Get().State }, func(state, _ plugin.State) {
		roseState.Set(mapPluginAgentState(state))
	})
	type pluginCfgKey struct {
		writeMode string
		transport string
		dryRun    bool
	}
	ui.Watch(func() pluginCfgKey {
		cfg := st.PluginConfig.Get()
		return pluginCfgKey{
			writeMode: pluginStringCfg(cfg, "write_mode", moodlemcp.WriteModeReadOnly),
			transport: pluginStringCfg(cfg, "transport", "stdio"),
			dryRun:    pluginBoolCfg(cfg, "dry_run_default", true),
		}
	}, func(k, _ pluginCfgKey) {
		if idx := indexOf(writeModes, k.writeMode, 0); writeIdx.Peek() != idx {
			writeIdx.Set(idx)
		}
		if idx := indexOf(transports, k.transport, 0); transIdx.Peek() != idx {
			transIdx.Set(idx)
		}
		if dryRunSig.Peek() != k.dryRun {
			dryRunSig.Set(k.dryRun)
		}
	})
	ui.Watch(writeIdx.Get, func(i, prev int) {
		if i == prev || i < 0 || i >= len(writeModes) {
			return
		}
		want := writeModes[i]
		if pluginStringCfg(st.PluginConfig.Peek(), "write_mode", moodlemcp.WriteModeReadOnly) == want {
			return
		}
		if st.Actions.OnConfigurePlugin != nil {
			st.Actions.OnConfigurePlugin(moodlemcp.PluginID, map[string]any{"write_mode": want})
		}
	})
	ui.Watch(transIdx.Get, func(i, prev int) {
		if i == prev || i < 0 || i >= len(transports) {
			return
		}
		want := transports[i]
		if pluginStringCfg(st.PluginConfig.Peek(), "transport", "stdio") == want {
			return
		}
		if st.Actions.OnConfigurePlugin != nil {
			st.Actions.OnConfigurePlugin(moodlemcp.PluginID, map[string]any{"transport": want})
		}
	})
	ui.Watch(dryRunSig.Get, func(v, prev bool) {
		if v == prev {
			return
		}
		if pluginBoolCfg(st.PluginConfig.Peek(), "dry_run_default", true) == v {
			return
		}
		if st.Actions.OnConfigurePlugin != nil {
			st.Actions.OnConfigurePlugin(moodlemcp.PluginID, map[string]any{"dry_run_default": v})
		}
	})

	allowLoops := func() bool {
		return motion.CustomLoopsAllowed(st.Settings.Get().Motion, c.Preferences().ReduceMotion)
	}

	copyText := func(text, toastMsg string) {
		if strings.TrimSpace(text) == "" {
			return
		}
		if st.Actions.OnCopyText != nil {
			st.Actions.OnCopyText(text, toastMsg)
			return
		}
		mygo.Clipboard.WriteText(text)
		if st.Actions.OnToast != nil && toastMsg != "" {
			st.Actions.OnToast(toastMsg)
		}
	}

	openBindingInspector := func() {
		if st.Actions.OnOpenInspector == nil {
			return
		}
		st.Actions.OnOpenInspector("砺儒云连接与绑定", func() {
			widgets.MoodleBindingPanel(widgets.MoodleBindingOptions{
				Bound:            st.MoodleTokenBound.Get,
				Mode:             func() string { return st.Settings.Get().MoodleTokenMode },
				PairingActive:    st.PairingActive.Get,
				PairingQRPng:     st.PairingQRPng.Get,
				PairingExpiresAt: st.PairingExpiresAt.Get,
				PairingStatus:    st.PairingStatus.Get,
				PairingError:     st.PairingError.Get,
				OnModeChange:     st.Actions.OnSetMoodleTokenMode,
				OnStartPairing:   st.Actions.OnStartLanPairing,
				OnStopPairing:    st.Actions.OnStopLanPairing,
				OnSubmitManual:   st.Actions.OnSaveMoodleToken,
				OnFetchDirect:    st.Actions.OnFetchMoodleTokenDirect,
				OnResetExplicit:  st.Actions.OnResetMoodleTokenExplicit,
				OnReadClipboard:  mygo.Clipboard.ReadText,
			})
		})
	}

	scenarios := moodlemcp.ScenarioPrompts()

	ui.ScrollView().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Dynamic(func() s.Attr {
			if st.CompactVertical.Get() {
				return s.Padding(10, 14, 36, 14)
			}
			return s.Padding(theme.PadPage, theme.PadPage, 36, theme.PadPage)
		}),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.MaxWidth(860), s.Gap(20)).Children(func() {
				// ------------------------------------------------------------
				// Section 1: Hero Card ("让 AI 帮我处理砺儒云")
				// ------------------------------------------------------------
				renderPluginHeroSection(st, enabledSig, roseState, hoveredHero, allowLoops, openBindingInspector)

				// ------------------------------------------------------------
				// Section 2: "试试这样问 AI" (Copyable Scenario Prompt Gallery)
				// ------------------------------------------------------------
				renderScenarioPromptsSection(st, scenarios, copyText)

				// ------------------------------------------------------------
				// Section 3: "连接我的 AI 工具" (Grouped, Plain-Language)
				// ------------------------------------------------------------
				renderAgentConnectionsSection(st, showUninstalled, copyText)

				// ------------------------------------------------------------
				// Section 4: "安全权限与绑定" (Human-Readable)
				// ------------------------------------------------------------
				renderSecurityAndBindingSection(st, writeIdx, openBindingInspector)

				// ------------------------------------------------------------
				// Section 5: "高级选项与诊断" (Collapsed by Default)
				// ------------------------------------------------------------
				renderAdvancedDiagnosticsSection(st, advancedOpen, transIdx, dryRunSig, copyText)
			})
		})
	})
}

func renderPluginHeroSection(
	st *State,
	enabledSig *ui.Signal[bool],
	roseState *ui.Signal[widgets.AgentState],
	hoveredHero *ui.Signal[bool],
	allowLoops func() bool,
	openBindingInspector func(),
) {
	hero := ui.Column().
		Style(
			s.Width(s.Fill),
			s.Padding(18, 20),
			s.Gap(14),
			s.Radius(theme.RadiusLG),
			s.Background(theme.C.CardSurface),
			s.BorderWidth(1),
			s.Dynamic(func() s.Attr {
				if hoveredHero.Get() && st.PluginStatus.Get().State == plugin.Ready {
					return s.BorderColor(theme.C.Ink.Alpha(0.24))
				}
				return s.BorderColor(theme.C.CardStroke)
			}),
			ui.Animate(motion.CardHover()),
		).
		OnHover(func(over bool) { hoveredHero.Set(over) })

	hero.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14)).Children(func() {
			// 48x48 rounded emblem
			ui.Box().Style(
				s.Size(48),
				s.Radius(theme.RadiusMD),
				s.Background(theme.C.StackSurface1),
				s.BorderWidth(1),
				s.BorderColor(theme.C.HairlineSoft),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Shrink(0),
			).Children(func() {
				ui.Icon(icons.Duotone("plug")).Style(s.Size(28), s.TextColor(theme.C.Ink))
			})

			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.Text("让 AI 帮我处理砺儒云").Style(
						s.FontSize(16),
						s.FontWeight(s.Semibold),
						s.TextColor(theme.C.TextPrimary),
					)

					// Concise status pill
					ui.Row().Style(
						s.Align(s.Center),
						s.Gap(5),
						s.Height(24),
						s.Padding(0, 9),
						s.Radius(theme.RadiusSM),
						s.Background(theme.C.StackSurface1),
						s.Shrink(0),
					).Children(func() {
						widgets.RoseLoaderWithMotion(roseState, 15, "MCP 状态", allowLoops)
						ui.Text(func() string {
							return heroStatusLabel(st)
						}).Style(
							s.FontSize(11.5),
							s.FontWeight(s.Medium),
							s.NoWrap(true),
							theme.Tabular(),
							s.Dynamic(func() s.Attr {
								return s.TextColor(heroStatusColor(st))
							}),
						)
					})
				})

				ui.Text("连接常用 AI 工具后，可直接查询作业截止、课件、公告与测验，仅在本机运行").Style(
					s.FontSize(12.5),
					s.LineHeight(1.45),
					s.TextColor(theme.C.TextSecondary),
				)
			})

			ui.Switch(enabledSig, "").Label("启用砺儒云 AI 能力").Tooltip("启用或停用本地砺儒云 MCP 服务")
		})

		// Calm inline Step-1 binding bar when Moodle token is not yet bound.
		ui.Show(func() bool { return !st.MoodleTokenBound.Get() }, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(10, 12),
				s.Gap(10),
				s.Align(s.Center),
				s.Radius(theme.RadiusMD),
				s.Background(theme.C.StackSurface1),
				s.BorderWidth(1),
				s.BorderColor(theme.C.HairlineSoft),
			).Children(func() {
				ui.Icon(icons.Line("key-round")).Style(s.Size(15), s.TextColor(theme.C.UrgentAccent), s.Shrink(0))
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text("先绑定砺儒云，即可让 AI 查询课程与作业").Style(
						s.FontSize(12.5),
						s.FontWeight(s.Medium),
						s.TextColor(theme.C.TextPrimary),
					)
					ui.Text("支持手机扫码对齐，避免双端互相顶号").Style(
						s.FontSize(11.5),
						s.TextColor(theme.C.TextSecondary),
					)
				})
				widgets.Button("绑定砺儒云", widgets.ButtonOptions{
					Variant: widgets.VariantPrimary,
					Size:    widgets.SizeSM,
					Icon:    "shield-check",
				}, openBindingInspector)
			})
		})

		// Friendly last error banner with direct recovery action (only when present).
		ui.Show(func() bool { return st.PluginStatus.Get().LastErr != "" }, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(10, 12),
				s.Gap(10),
				s.Align(s.Center),
				s.Radius(theme.RadiusMD),
				s.Background(theme.C.Danger.Alpha(0.10)),
				s.BorderWidth(1),
				s.BorderColor(theme.C.Danger.Alpha(0.18)),
			).Children(func() {
				ui.Icon(icons.Line("triangle-alert")).Style(s.Size(15), s.TextColor(theme.C.Danger), s.Shrink(0))
				ui.Text(func() string {
					msg, _ := friendlyPluginError(st.PluginStatus.Get().LastErr)
					return msg
				}).Style(
					s.FontSize(12.5),
					s.LineHeight(1.4),
					s.TextColor(theme.C.Danger),
					s.Grow(1),
					s.MinWidth(0),
				)
				ui.Show(func() bool {
					_, needsRebind := friendlyPluginError(st.PluginStatus.Get().LastErr)
					return needsRebind
				}, func() {
					widgets.Button("重新绑定", widgets.ButtonOptions{
						Variant: widgets.VariantSecondary,
						Size:    widgets.SizeSM,
						Icon:    "key-round",
					}, openBindingInspector)
				}, func() {
					widgets.Button("重试", widgets.ButtonOptions{
						Variant: widgets.VariantGhost,
						Size:    widgets.SizeSM,
						Icon:    "rotate-cw",
					}, func() {
						if st.Actions.OnRefreshPlugin != nil {
							st.Actions.OnRefreshPlugin(moodlemcp.PluginID)
						}
					})
				})
			})
		})
	})
}

func renderScenarioPromptsSection(
	st *State,
	scenarios []moodlemcp.ScenarioPrompt,
	copyText func(text, toastMsg string),
) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			sectionEyebrow("试试这样问 AI")
			ui.Spacer()
			widgets.Button("复制 AI 引导语", widgets.ButtonOptions{
				Variant: widgets.VariantGhost,
				Size:    widgets.SizeSM,
				Icon:    "copy",
				Tooltip: "复制完整 AI 角色与安全引导语",
			}, func() {
				copyText(moodlemcp.AssistantGuidePrompt(), "已复制 AI 引导语，可直接粘贴给 AI")
			})
		})

		ui.Dynamic(func() {
			singleCol := st.CompactVertical.Get() || st.WindowWidth.Get() < theme.VerticalBreakpoint
			if singleCol {
				ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapItem)).Children(func() {
					for _, p := range scenarios {
						renderScenarioPromptCard(p, copyText)
					}
				})
				return
			}

			ui.Column().Style(s.Width(s.Fill), s.Gap(theme.GapItem)).Children(func() {
				for i := 0; i < len(scenarios); i += 2 {
					left := scenarios[i]
					hasRight := i+1 < len(scenarios)
					var right moodlemcp.ScenarioPrompt
					if hasRight {
						right = scenarios[i+1]
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(theme.GapItem)).Children(func() {
						ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							renderScenarioPromptCard(left, copyText)
						})
						ui.Box().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							if hasRight {
								renderScenarioPromptCard(right, copyText)
							}
						})
					})
				}
			})
		})
	})
}

func renderScenarioPromptCard(p moodlemcp.ScenarioPrompt, copyText func(text, toastMsg string)) {
	prompt := p
	card := widgets.GlassCard(
		theme.RadiusMD,
		s.Of(
			s.Width(s.Fill),
			s.Padding(12, 14),
			s.Gap(6),
			s.Cursor(s.CursorPointer),
		),
		func() {
			copyText(prompt.Prompt, "已复制提示词，可直接发给 AI")
		},
		func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Box().Style(
					s.Size(26),
					s.Radius(theme.RadiusSM),
					s.Background(theme.C.StackSurface1),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Shrink(0),
				).Children(func() {
					ui.Icon(icons.Line(prompt.Icon)).Style(s.Size(14), s.TextColor(theme.C.TextPrimary))
				})

				ui.Text(prompt.Title).Style(
					s.FontSize(13),
					s.FontWeight(s.Semibold),
					s.TextColor(theme.C.TextPrimary),
					s.Grow(1),
					s.MinWidth(0),
					s.SingleLine(true),
					s.Ellipsis("…"),
				)

				ui.Icon(icons.Line("copy")).Style(s.Size(13), s.TextColor(theme.C.TextTertiary), s.Shrink(0))
			})

			ui.Text(prompt.Prompt).Style(
				s.FontSize(11.5),
				s.TextColor(theme.C.TextSecondary),
				s.SingleLine(true),
				s.Ellipsis("…"),
			)
		},
	)
	card.Label("复制提示词：" + prompt.Title)
	if prompt.Description != "" {
		card.Tooltip(prompt.Description)
	}
}

func renderAgentConnectionsSection(
	st *State,
	showUninstalled *ui.Signal[bool],
	copyText func(text, toastMsg string),
) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			sectionEyebrow("连接我的 AI 工具")
			ui.Spacer()
			widgets.IconButton("rotate-cw", "重新扫描", func() {
				if st.Actions.OnDetectAgents != nil {
					st.Actions.OnDetectAgents()
				}
			})
		})

		ui.Dynamic(func() {
			agents := st.AgentStatuses.Get()
			compact := st.CompactVertical.Get() || st.WindowWidth.Get() < theme.VerticalBreakpoint

			if len(agents) == 0 {
				widgets.EmptyState(
					widgets.EmptyCard,
					"bot",
					"正在扫描本机 AI 工具",
					"稍候片刻将自动显示可接入的客户端",
					widgets.EmptyAction{Label: "重新扫描", Primary: false, OnClick: st.Actions.OnDetectAgents},
				)
				return
			}

			var detectedAuto []agentcfg.AgentInfo
			var guidedAgents []agentcfg.AgentInfo
			var uninstalledAuto []agentcfg.AgentInfo

			for _, ag := range agents {
				isGuided := ag.Group == agentcfg.GroupGuided || (ag.Group == "" && ag.ManualOnly)
				if isGuided {
					guidedAgents = append(guidedAgents, ag)
					continue
				}
				isDetected := ag.Detected || (ag.Group == "" && ag.State != agentcfg.StateNotInstalled)
				if isDetected {
					detectedAuto = append(detectedAuto, ag)
				} else {
					uninstalledAuto = append(uninstalledAuto, ag)
				}
			}

			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				// Group A: 已检测到
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(0, 4)).Children(func() {
						ui.Text("已检测到").Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(theme.C.TextTertiary))
						widgets.NumericTextStatic(fmt.Sprintf("%d", len(detectedAuto)), s.FontSize(11.5), s.TextColor(theme.C.TextMeta))
					})

					if len(detectedAuto) == 0 {
						widgets.CardStyled(s.Of(s.Padding(12, 16)), func() {
							ui.Text("暂未自动检测到支持的桌面 AI 客户端，可使用下方引导接入或展开未检测到列表手动写入。").Style(
								s.FontSize(12),
								s.TextColor(theme.C.TextSecondary),
							)
						})
					} else {
						widgets.CardStyled(s.Of(s.Padding(4, 16), s.Gap(0)), func() {
							for i, ag := range detectedAuto {
								renderDetectedAgentRow(st, ag, i == len(detectedAuto)-1, copyText)
							}
						})
					}
				})

				// Group B: 引导接入（豆包工作等）
				if len(guidedAgents) > 0 {
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Text("引导接入（豆包工作等）").Style(
							s.FontSize(11.5),
							s.FontWeight(s.Medium),
							s.TextColor(theme.C.TextTertiary),
							s.Padding(0, 4),
						)
						widgets.CardStyled(s.Of(s.Padding(4, 16), s.Gap(0)), func() {
							for i, ag := range guidedAgents {
								renderGuidedAgentRow(st, ag, i == len(guidedAgents)-1, compact, copyText)
							}
						})
					})
				}

				// Group C: 未检测到（N 个）— collapsed accordion by default
				if len(uninstalledAuto) > 0 {
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						expanded := showUninstalled.Get()
						toggleRow := ui.Row().
							Role(ui.RoleButton).
							Focusable().
							Label(fmt.Sprintf("未检测到 %d 个工具", len(uninstalledAuto))).
							Style(
								s.Width(s.Fill),
								s.Align(s.Center),
								s.Gap(8),
								s.Padding(8, 12),
								s.Radius(theme.RadiusMD),
								s.Background(theme.C.StackSurface1),
								s.Cursor(s.CursorPointer),
								s.Hover(s.Background(theme.C.GlassSelected)),
								ui.Animate(motion.CardHover()),
							).
							OnClick(func() {
								showUninstalled.Set(!showUninstalled.Peek())
							})

						toggleRow.Children(func() {
							chev := "chevron-down"
							if expanded {
								chev = "chevron-up"
							}
							ui.Icon(icons.Line(chev)).Style(s.Size(14), s.TextColor(theme.C.TextTertiary), s.Shrink(0))
							ui.Text(fmt.Sprintf("未检测到（%d 个）", len(uninstalledAuto))).Style(
								s.FontSize(12),
								s.FontWeight(s.Medium),
								s.TextColor(theme.C.TextSecondary),
								theme.Tabular(),
								s.Grow(1),
							)
							hint := "展开"
							if expanded {
								hint = "收起"
							}
							ui.Text(hint).Style(s.FontSize(11.5), s.TextColor(theme.C.TextTertiary))
						})

						if expanded {
							widgets.CardStyled(s.Of(s.Padding(4, 16), s.Gap(0)), func() {
								for i, ag := range uninstalledAuto {
									renderUninstalledAgentRow(st, ag, i == len(uninstalledAuto)-1, copyText)
								}
							})
						}
					})
				}
			})
		})
	})
}

func renderDetectedAgentRow(
	st *State,
	ag agentcfg.AgentInfo,
	last bool,
	copyText func(text, toastMsg string),
) {
	a := ag
	icoName, icoColor, badgeLabel, badgeKind := detectedAgentMeta(a.State)

	rowStyle := s.Of(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(10),
		s.Padding(10, 0),
	)
	if !last {
		rowStyle = s.Of(
			rowStyle,
			s.BorderWidth(s.Pad(0, 0, 1, 0)),
			s.BorderColor(theme.C.HairlineSoft),
		)
	}

	ui.Row().Style(rowStyle).Children(func() {
		ui.Icon(icons.Line(icoName)).Style(s.Size(16), s.TextColor(icoColor), s.Shrink(0)).Tooltip(badgeLabel)

		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				ui.Text(a.Name).Style(
					s.FontSize(13.5),
					s.FontWeight(s.Medium),
					s.TextColor(theme.C.TextPrimary),
				)
				widgets.StatusBadge(badgeLabel, "", badgeKind)
			})

			sub := ""
			if a.State == agentcfg.StateUpToDate && a.PostImportHint != "" {
				sub = a.PostImportHint
			} else if a.State == agentcfg.StateConflict || a.State == agentcfg.StateConfigInvalid || a.State == agentcfg.StateNeedsUpdate {
				sub = a.Detail
			}
			if sub != "" {
				ui.Text(sub).
					Style(
						s.FontSize(11.5),
						s.TextColor(theme.C.TextTertiary),
						s.SingleLine(true),
						s.Ellipsis("…"),
					).
					Tooltip(sub)
			}
		})

		// Single crisp primary/secondary CTA per state.
		switch a.State {
		case agentcfg.StateUpToDate:
			widgets.Button("移除", widgets.ButtonOptions{
				Variant: widgets.VariantText,
				Size:    widgets.SizeSM,
				Label:   "移除 " + a.Name,
			}, func() {
				if st.Actions.OnRemoveAgent != nil {
					st.Actions.OnRemoveAgent(string(a.ID))
				}
			})
		case agentcfg.StateNeedsUpdate:
			widgets.Button("更新", widgets.ButtonOptions{
				Variant: widgets.VariantPrimary,
				Size:    widgets.SizeSM,
				Label:   "更新 " + a.Name,
			}, func() {
				if st.Actions.OnImportAgent != nil {
					st.Actions.OnImportAgent(string(a.ID), false)
				}
			})
		case agentcfg.StateConflict:
			widgets.Button("覆盖", widgets.ButtonOptions{
				Variant: widgets.VariantSecondary,
				Size:    widgets.SizeSM,
				Label:   "覆盖 " + a.Name,
			}, func() {
				if st.Actions.OnImportAgent != nil {
					st.Actions.OnImportAgent(string(a.ID), true)
				}
			})
		case agentcfg.StateConfigInvalid:
			widgets.Button("复制配置", widgets.ButtonOptions{
				Variant: widgets.VariantSecondary,
				Size:    widgets.SizeSM,
				Icon:    "copy",
				Label:   "复制 " + a.Name + " 配置",
			}, func() {
				copyText(a.Snippet, "已复制 "+a.Name+" 配置片段")
			})
		default: // StateNotConfigured
			widgets.Button("一键接入", widgets.ButtonOptions{
				Variant: widgets.VariantPrimary,
				Size:    widgets.SizeSM,
				Label:   "一键接入 " + a.Name,
			}, func() {
				if st.Actions.OnImportAgent != nil {
					st.Actions.OnImportAgent(string(a.ID), false)
				}
			})
		}
	})
}

func renderGuidedAgentRow(
	st *State,
	ag agentcfg.AgentInfo,
	last bool,
	compact bool,
	copyText func(text, toastMsg string),
) {
	a := ag
	containerStyle := s.Of(
		s.Width(s.Fill),
		s.Padding(11, 0),
		s.Gap(10),
	)
	if !last {
		containerStyle = s.Of(
			containerStyle,
			s.BorderWidth(s.Pad(0, 0, 1, 0)),
			s.BorderColor(theme.C.HairlineSoft),
		)
	}

	if a.ID == agentcfg.AgentDoubaoWork {
		doubaoActions := func() {
			widgets.Button("生成技能包", widgets.ButtonOptions{
				Variant: widgets.VariantPrimary,
				Size:    widgets.SizeSM,
				Icon:    "file-down",
				Loading: st.DoubaoExporting.Get,
			}, func() {
				if st.Actions.OnExportDoubaoPack != nil {
					st.Actions.OnExportDoubaoPack()
				}
			})
			widgets.Button("复制配置口令", widgets.ButtonOptions{
				Variant: widgets.VariantGhost,
				Size:    widgets.SizeSM,
				Icon:    "copy",
			}, func() {
				if st.Actions.OnCopyDoubaoPrompt != nil {
					st.Actions.OnCopyDoubaoPrompt()
					return
				}
				copyText(a.Snippet, "已复制豆包配置口令")
			})
		}

		ui.Column().Style(containerStyle).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Box().Style(
					s.Size(34),
					s.Radius(theme.RadiusSM),
					s.Background(theme.C.StackSurface1),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Shrink(0),
				).Children(func() {
					ui.Icon(icons.Line("sparkle")).Style(s.Size(16), s.TextColor(theme.C.Ink))
				})

				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(a.Name).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
						widgets.StatusBadge("技能包 / 口令", "", widgets.BadgeNeutral)
					})
					ui.Text("导出本地技能包导入豆包，或复制配置口令直接对话接入").Style(
						s.FontSize(11.5),
						s.TextColor(theme.C.TextSecondary),
						s.SingleLine(true),
						s.Ellipsis("…"),
					)
				})

				if !compact {
					ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Shrink(0)).Children(doubaoActions)
				}
			})

			if compact {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(doubaoActions)
			}
		})
		return
	}

	ui.Row().Style(s.Of(containerStyle, s.Align(s.Center))).Children(func() {
		ui.Icon(icons.Line("bot")).Style(s.Size(16), s.TextColor(theme.C.TextSecondary), s.Shrink(0))
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(a.Name).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.TextColor(theme.C.TextPrimary))
			hint := guidedClientHint(a)
			if hint != "" {
				ui.Text(hint).
					Style(s.FontSize(11.5), s.TextColor(theme.C.TextTertiary), s.SingleLine(true), s.Ellipsis("…")).
					Tooltip(hint)
			}
		})
		widgets.Button("复制配置", widgets.ButtonOptions{
			Variant: widgets.VariantSecondary,
			Size:    widgets.SizeSM,
			Icon:    "copy",
			Label:   "复制 " + a.Name + " 配置",
		}, func() {
			copyText(a.Snippet, "已复制 "+a.Name+" 配置片段")
		})
	})
}

func renderUninstalledAgentRow(
	st *State,
	ag agentcfg.AgentInfo,
	last bool,
	copyText func(text, toastMsg string),
) {
	a := ag
	rowStyle := s.Of(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(10),
		s.Padding(9, 0),
	)
	if !last {
		rowStyle = s.Of(
			rowStyle,
			s.BorderWidth(s.Pad(0, 0, 1, 0)),
			s.BorderColor(theme.C.HairlineSoft),
		)
	}

	ui.Row().Style(rowStyle).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(a.Name).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(theme.C.TextSecondary))
			if a.ConfigPath != "" {
				ui.Text(a.ConfigPath).
					Style(s.FontSize(11), s.TextColor(theme.C.TextTertiary), s.SingleLine(true), s.Ellipsis("…")).
					Tooltip(a.ConfigPath)
			}
		})

		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Shrink(0)).Children(func() {
			widgets.Button("仍要写入", widgets.ButtonOptions{
				Variant: widgets.VariantGhost,
				Size:    widgets.SizeSM,
				Label:   "仍要写入 " + a.Name,
			}, func() {
				if st.Actions.OnImportAgent != nil {
					st.Actions.OnImportAgent(string(a.ID), false)
				}
			})
			widgets.Button("复制配置", widgets.ButtonOptions{
				Variant: widgets.VariantText,
				Size:    widgets.SizeSM,
				Label:   "复制 " + a.Name + " 配置",
			}, func() {
				copyText(a.Snippet, "已复制 "+a.Name+" 配置片段")
			})
		})
	})
}

func renderSecurityAndBindingSection(
	st *State,
	writeIdx *ui.Signal[int],
	openBindingInspector func(),
) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		sectionEyebrow("安全权限与绑定")

		widgets.CardStyled(s.Of(s.Padding(16, 18), s.Gap(14)), func() {
			// Block 1: AI 操作权限
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Wrap(true)).Children(func() {
					ui.Text("AI 操作权限").Style(
						s.FontSize(13.5),
						s.FontWeight(s.Medium),
						s.TextColor(theme.C.TextPrimary),
						s.Grow(1),
					)
					widgets.IconSegmented(writeIdx, "AI 操作权限", []widgets.IconTabItem{
						{ID: "ro", Icon: "eye", Label: "仅查询", ShowLabel: true},
						{ID: "confirm", Icon: "shield-check", Label: "写入前先确认", ShowLabel: true},
						{ID: "allow", Icon: "plug", Label: "直接允许", ShowLabel: true},
					})
				})

				ui.Text(func() string {
					switch writeIdx.Get() {
					case 1:
						return "AI 可协助草拟与准备提交，但涉及正式提交、撤回或发消息前必须经你确认。"
					case 2:
						return "允许 AI 直接执行受支持的写入操作（在线测验仍保持只读，不会自动作答）。"
					default:
						return "AI 只能查看课程、作业、公告与课件，不能替你提交或发送任何内容。"
					}
				}).Style(
					s.FontSize(12),
					s.LineHeight(1.45),
					s.TextColor(theme.C.TextSecondary),
				)
			})

			// Hairline divider
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(theme.C.HairlineSoft))

			// Block 2: 砺儒云连接
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.Text("砺儒云连接").Style(
							s.FontSize(13.5),
							s.FontWeight(s.Medium),
							s.TextColor(theme.C.TextPrimary),
						)
						ui.Dynamic(func() {
							if st.MoodleTokenBound.Get() {
								widgets.StatusBadge("已绑定", "shield-check", widgets.BadgeSuccess)
							} else {
								widgets.StatusBadge("未绑定", "lock", widgets.BadgeUrgent)
							}
						})
					})

					ui.Text(func() string {
						if st.Settings.Get().MoodleTokenMode == domain.MoodleModeStandalone {
							return "连接方式：仅电脑端独立"
						}
						return "连接方式：双端同步"
					}).Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary))
				})

				widgets.Button("管理绑定", widgets.ButtonOptions{
					Variant: widgets.VariantSecondary,
					Size:    widgets.SizeSM,
					Icon:    "key-round",
				}, openBindingInspector)
			})
		})
	})
}

func renderAdvancedDiagnosticsSection(
	st *State,
	advancedOpen *ui.Signal[bool],
	transIdx *ui.Signal[int],
	dryRunSig *ui.Signal[bool],
	copyText func(text, toastMsg string),
) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		toggle := ui.Row().
			Role(ui.RoleButton).
			Focusable().
			Label("高级选项与诊断").
			Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(10),
				s.Padding(12, 16),
				s.Radius(theme.RadiusLG),
				s.Background(theme.C.CardSurface),
				s.BorderWidth(1),
				s.BorderColor(theme.C.CardStroke),
				s.Cursor(s.CursorPointer),
				s.Hover(s.Background(theme.C.StackSurface1)),
				ui.Animate(motion.CardHover()),
			).
			OnClick(func() {
				advancedOpen.Set(!advancedOpen.Peek())
			})

		toggle.Children(func() {
			ui.Icon(icons.Line("sliders")).Style(s.Size(15), s.TextColor(theme.C.TextSecondary), s.Shrink(0))
			ui.Text("高级选项与诊断").Style(
				s.FontSize(13),
				s.FontWeight(s.Semibold),
				s.TextColor(theme.C.TextPrimary),
				s.Grow(1),
			)
			ui.Text("传输协议 · 能力矩阵 · 调用日志").Style(
				s.FontSize(11.5),
				s.TextColor(theme.C.TextTertiary),
				s.SingleLine(true),
			)
			ui.Icon(func() *ui.SVG {
				if advancedOpen.Get() {
					return icons.Line("chevron-up")
				}
				return icons.Line("chevron-down")
			}).Style(s.Size(15), s.TextColor(theme.C.TextTertiary), s.Shrink(0))
		})

		ui.Show(advancedOpen.Get, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				// 1. Transport, executable path & generic config snippets
				widgets.CardStyled(s.Of(s.Padding(14, 18), s.Gap(12)), func() {
					ui.Text("连接参数与通用配置").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))

					configRow("传输方式", func() {
						widgets.IconSegmented(transIdx, "传输方式", []widgets.IconTabItem{
							{ID: "stdio", Icon: "server", Label: "stdio", ShowLabel: true},
							{ID: "http", Icon: "external-link", Label: "HTTP", ShowLabel: true},
						})
					})

					configRow("默认预演 (Dry-Run)", func() {
						ui.Switch(dryRunSig, "").Label("默认预演")
					})

					ui.Show(func() bool { return st.MCPExePath.Get() != "" }, func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(4, 0)).Children(func() {
							ui.Text("可执行路径").Style(s.FontSize(12.5), s.TextColor(theme.C.TextSecondary), s.Shrink(0))
							ui.Text(func() string { return st.MCPExePath.Get() }).Style(
								s.FontSize(11.5),
								s.TextColor(theme.C.TextTertiary),
								s.Grow(1),
								s.MinWidth(0),
								s.SingleLine(true),
								s.Ellipsis("…"),
							)
							widgets.Button("复制路径", widgets.ButtonOptions{
								Variant: widgets.VariantGhost,
								Size:    widgets.SizeSM,
								Icon:    "copy",
							}, func() {
								copyText(st.MCPExePath.Peek(), "已复制可执行文件路径")
							})
						})
					})

					ui.Row().Style(
						s.Width(s.Fill),
						s.Align(s.Center),
						s.Gap(8),
						s.Wrap(true),
						s.Padding(8, 0, 0, 0),
						s.BorderWidth(s.Pad(1, 0, 0, 0)),
						s.BorderColor(theme.C.HairlineSoft),
					).Children(func() {
						widgets.Button("复制通用 JSON", widgets.ButtonOptions{
							Variant: widgets.VariantSecondary,
							Size:    widgets.SizeSM,
							Icon:    "copy",
						}, func() {
							if st.Actions.OnCopyGenericJSON != nil {
								st.Actions.OnCopyGenericJSON()
							}
						})
						widgets.Button("复制通用 TOML", widgets.ButtonOptions{
							Variant: widgets.VariantSecondary,
							Size:    widgets.SizeSM,
							Icon:    "copy",
						}, func() {
							if st.Actions.OnCopyGenericTOML != nil {
								st.Actions.OnCopyGenericTOML()
							}
						})
						widgets.Button("刷新能力探测", widgets.ButtonOptions{
							Variant: widgets.VariantSecondary,
							Size:    widgets.SizeSM,
							Icon:    "rotate-cw",
						}, func() {
							if st.Actions.OnRefreshPlugin != nil {
								st.Actions.OnRefreshPlugin(moodlemcp.PluginID)
							}
						})
					})
				})

				// 2. Compact 22-tool capability matrix
				ui.Dynamic(func() {
					tools := st.PluginTools.Get()
					widgets.CardStyled(s.Of(s.Padding(14, 18), s.Gap(10)), func() {
						avail := countAvailableTools(tools)
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text("工具能力矩阵").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
							widgets.NumericTextStatic(
								fmt.Sprintf("%d / %d 可用", avail, len(tools)),
								s.FontSize(11.5),
								s.TextColor(theme.C.TextTertiary),
							)
						})

						if len(tools) == 0 {
							widgets.EmptyState(widgets.EmptyRow, "server", "暂无能力探测记录", "")
							return
						}

						ui.Column().Style(s.Width(s.Fill)).Children(func() {
							for i, t := range tools {
								tool := t
								srcKind := widgets.BadgeNeutral
								srcLabel := tool.Source
								if srcLabel == "" {
									srcLabel = "unavailable"
								}
								switch srcLabel {
								case "wstoken":
									srcKind = widgets.BadgeSuccess
								case "sso":
									srcKind = widgets.BadgeInk
								}
								tierLabel := "读"
								if tool.Tier == 1 {
									tierLabel = "T1"
								} else if tool.Tier == 2 {
									tierLabel = "T2"
								}
								dotCol := theme.C.PendingDot
								if tool.Available {
									dotCol = theme.C.Success
								}
								rowSt := s.Of(
									s.Width(s.Fill),
									s.Align(s.Center),
									s.Gap(8),
									s.Padding(6, 0),
								)
								if i < len(tools)-1 {
									rowSt = s.Of(
										rowSt,
										s.BorderWidth(s.Pad(0, 0, 1, 0)),
										s.BorderColor(theme.C.HairlineSoft),
									)
								}
								ui.Row().Style(rowSt).Children(func() {
									widgets.DotBadge(dotCol, 7)
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
										ui.Text(tool.Name).Style(
											s.FontSize(12),
											s.FontWeight(s.Medium),
											s.TextColor(theme.C.TextPrimary),
											s.SingleLine(true),
											s.Ellipsis("…"),
										)
										if tool.Title != "" {
											ui.Text(tool.Title).Style(
												s.FontSize(11),
												s.TextColor(theme.C.TextTertiary),
												s.SingleLine(true),
												s.Ellipsis("…"),
											)
										}
									})
									widgets.StatusBadge(tierLabel, "", widgets.BadgeNeutral)
									widgets.StatusBadge(srcLabel, "", srcKind)
								})
							}
						})
					})
				})

				// 3. Recent mcp_audit call log
				ui.Dynamic(func() {
					audits := st.PluginAudits.Get()
					widgets.CardStyled(s.Of(s.Padding(14, 18), s.Gap(10)), func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text("最近调用日志").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary))
							widgets.NumericTextStatic(fmt.Sprintf("%d", len(audits)), s.FontSize(11.5), s.TextColor(theme.C.TextTertiary))
							ui.Spacer()
							if len(audits) > 0 {
								widgets.Button("清空", widgets.ButtonOptions{
									Variant: widgets.VariantText,
									Size:    widgets.SizeSM,
								}, func() {
									if st.Actions.OnClearPluginAudit != nil {
										st.Actions.OnClearPluginAudit(moodlemcp.PluginID)
									}
								})
							}
						})

						if len(audits) == 0 {
							widgets.EmptyState(widgets.EmptyRow, "clock", "暂无调用记录", "")
							return
						}

						ui.Column().Style(s.Width(s.Fill)).Children(func() {
							for i, entry := range audits {
								e := entry
								ico := "circle-check"
								color := theme.C.Success
								if e.ResultCode != "" && e.ResultCode != "ok" {
									ico = "circle-alert"
									color = theme.C.UrgentAccent
								}
								rowSt := s.Of(
									s.Width(s.Fill),
									s.Align(s.Center),
									s.Gap(8),
									s.Padding(6, 0),
								)
								if i < len(audits)-1 {
									rowSt = s.Of(
										rowSt,
										s.BorderWidth(s.Pad(0, 0, 1, 0)),
										s.BorderColor(theme.C.HairlineSoft),
									)
								}
								ui.Row().Style(rowSt).Children(func() {
									ui.Icon(icons.Line(ico)).Style(s.Size(14), s.TextColor(color), s.Shrink(0))
									widgets.NumericTextStatic(e.CreatedAt.Format("15:04:05"), s.FontSize(11.5), s.TextColor(theme.C.TextTertiary), s.MinWidth(56))
									ui.Text(e.Tool).Style(
										s.FontSize(12),
										s.TextColor(theme.C.TextPrimary),
										s.Grow(1),
										s.MinWidth(0),
										s.SingleLine(true),
										s.Ellipsis("…"),
									)
									if e.Source != "" {
										widgets.StatusBadge(e.Source, "", widgets.BadgeNeutral)
									}
									widgets.NumericTextStatic(fmt.Sprintf("%dms", e.DurationMS), s.FontSize(11.5), s.TextColor(theme.C.TextTertiary), s.MinWidth(48), s.TextAlign(s.End))
								})
							}
						})
					})
				})
			})
		})
	})
}

func sectionEyebrow(title string) {
	ui.Text(title).Style(
		s.FontSize(12),
		s.FontWeight(s.Semibold),
		s.TextColor(theme.C.TextTertiary),
		s.Padding(0, 4),
	)
}

func configRow(label string, control func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(12),
		s.Padding(4, 0),
		s.Wrap(true),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.TextColor(theme.C.TextSecondary), s.Grow(1))
		control()
	})
}

func heroStatusLabel(st *State) string {
	if !st.PluginEnabled.Get() {
		return "已停用"
	}
	ps := st.PluginStatus.Get()
	if ps.State == plugin.Stopped {
		return "已停用"
	}
	if !st.MoodleTokenBound.Get() {
		return "待绑定砺儒云"
	}
	switch ps.State {
	case plugin.Ready:
		avail := countAvailableTools(st.PluginTools.Get())
		if avail > 0 {
			return fmt.Sprintf("已就绪 · %d 项能力", avail)
		}
		return "已就绪"
	case plugin.Starting:
		return "探测能力中"
	case plugin.NeedsAuth:
		return "待绑定砺儒云"
	case plugin.Error:
		if _, needsRebind := friendlyPluginError(ps.LastErr); needsRebind {
			return "密钥已失效"
		}
		if ps.Detail != "" {
			return ps.Detail
		}
		return "连接异常"
	default:
		if ps.Detail != "" {
			return ps.Detail
		}
		return ps.State.String()
	}
}

func heroStatusColor(st *State) s.Color {
	if !st.PluginEnabled.Get() {
		return theme.C.TextTertiary
	}
	ps := st.PluginStatus.Get()
	if ps.State == plugin.Stopped {
		return theme.C.TextTertiary
	}
	if !st.MoodleTokenBound.Get() || ps.State == plugin.NeedsAuth {
		return theme.C.UrgentAccent
	}
	switch ps.State {
	case plugin.Ready:
		return theme.C.Success
	case plugin.Error:
		return theme.C.Danger
	default:
		return theme.C.TextSecondary
	}
}

func friendlyPluginError(raw string) (msg string, needsRebind bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", false
	}
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "invalidtoken") || strings.Contains(s, "无效令牌") || strings.Contains(s, "找不到令牌"):
		return "砺儒云密钥已失效（通常因为手机端重新绑定过），请重新同步或获取密钥", true
	case strings.Contains(s, "未绑定") || strings.Contains(lower, "no wstoken") || strings.Contains(lower, "missing token"):
		return "尚未绑定砺儒云密钥，绑定后即可正常使用", true
	case strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline") || strings.Contains(lower, "connection refused") || strings.Contains(lower, "no such host") || strings.Contains(lower, "eof"):
		return "连接砺儒云失败，请检查校园网或网络状态后重试", false
	case strings.Contains(lower, "401") || strings.Contains(lower, "403") || strings.Contains(s, "会话"):
		return "砺儒云授权已过期，请重新绑定密钥或重新登录", true
	default:
		if idx := strings.Index(s, ":"); idx > 0 && idx < 24 {
			prefix := strings.TrimSpace(s[:idx])
			asciiOnly := true
			for _, r := range prefix {
				if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
					asciiOnly = false
					break
				}
			}
			if asciiOnly {
				if rest := strings.TrimSpace(s[idx+1:]); rest != "" {
					s = rest
				}
			}
		}
		return s, false
	}
}

func countAvailableTools(tools []plugin.Tool) int {
	n := 0
	for _, t := range tools {
		if t.Available {
			n++
		}
	}
	return n
}

func mapPluginAgentState(st plugin.State) widgets.AgentState {
	switch st {
	case plugin.Starting:
		return widgets.AgentWorking
	case plugin.Ready:
		return widgets.AgentDone
	case plugin.NeedsConfirm:
		return widgets.AgentWaiting
	case plugin.NeedsAuth, plugin.Error:
		return widgets.AgentError
	default:
		return widgets.AgentIdle
	}
}

func detectedAgentMeta(st agentcfg.State) (icon string, color s.Color, label string, kind widgets.BadgeKind) {
	switch st {
	case agentcfg.StateUpToDate:
		return "circle-check", theme.C.Success, "已接入", widgets.BadgeSuccess
	case agentcfg.StateNeedsUpdate:
		return "rotate-cw", theme.C.UrgentAccent, "需更新", widgets.BadgeUrgent
	case agentcfg.StateConflict:
		return "circle-alert", theme.C.UrgentAccent, "配置冲突", widgets.BadgeUrgent
	case agentcfg.StateConfigInvalid:
		return "circle-alert", theme.C.Danger, "配置异常", widgets.BadgeDanger
	default:
		return "bot", theme.C.TextSecondary, "可一键接入", widgets.BadgeNeutral
	}
}

func guidedClientHint(ag agentcfg.AgentInfo) string {
	switch ag.ID {
	case agentcfg.AgentCherryStudio:
		return "在 Cherry Studio「设置 → MCP 服务器 → 从 JSON 导入」中粘贴配置"
	case agentcfg.AgentT3Code:
		return "在 T3 Code「设置 → MCP 配置」中粘贴下方配置片段"
	default:
		return ag.Detail
	}
}

func pluginStringCfg(cfg map[string]any, key, fallback string) string {
	if cfg == nil {
		return fallback
	}
	if v, ok := cfg[key].(string); ok && v != "" {
		return v
	}
	return fallback
}

func pluginBoolCfg(cfg map[string]any, key string, fallback bool) bool {
	if cfg == nil {
		return fallback
	}
	if v, ok := cfg[key].(bool); ok {
		return v
	}
	return fallback
}

func indexOf(list []string, target string, fallback int) int {
	for i, item := range list {
		if item == target {
			return i
		}
	}
	return fallback
}
