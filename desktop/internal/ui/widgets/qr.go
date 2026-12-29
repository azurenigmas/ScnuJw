package widgets

import (
	"fmt"
	"strings"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// MoodleBindingOptions configures MoodleBindingPanel.
type MoodleBindingOptions struct {
	Bound            func() bool
	Mode             func() string
	PairingActive    func() bool
	PairingQRPng     func() []byte
	PairingExpiresAt func() int64
	PairingStatus    func() string
	PairingError     func() string
	OnModeChange     func(mode string)
	OnStartPairing   func()
	OnStopPairing    func()
	OnSubmitManual   func(token string)
	OnFetchDirect    func()
	OnResetExplicit  func()
	OnReadClipboard  func() string
}

// MoodleBindingPanel renders the dual-mode Moodle wstoken binding panel:
//   - Mode 1 (mobile_sync): Live LAN QR code (196x196 white frame) + conditional 1s
//     countdown (zero idle ui.Loop) + collapsible manual 32-char token fallback.
//   - Mode 2 (standalone): Concise session warning + non-destructive direct fetch +
//     two-step guarded reset confirmation.
func MoodleBindingPanel(opts MoodleBindingOptions) ui.Element {
	c := ui.Current()

	modeToIdx := func(m string) int {
		if m == domain.MoodleModeStandalone {
			return 1
		}
		return 0
	}
	idxToMode := func(i int) string {
		if i == 1 {
			return domain.MoodleModeStandalone
		}
		return domain.MoodleModeMobileSync
	}

	initMode := domain.MoodleModeMobileSync
	if opts.Mode != nil {
		if m := ui.Untrack(opts.Mode); m != "" {
			initMode = m
		}
	}
	modeIdx := ui.NewSignal(modeToIdx(initMode))
	manualOpen := ui.NewSignal(false)
	draft := ui.NewSignal("")
	resetArmed := ui.NewSignal(false)
	qrImg := ui.NewSignalFunc[ui.ImageSource](nil, nil)
	remainingSec := ui.NewSignal(0)

	var cancelTick func()
	var cancelResetArm func()

	stopTick := func() {
		if cancelTick != nil {
			cancelTick()
			cancelTick = nil
		}
	}
	stopResetArm := func() {
		if cancelResetArm != nil {
			cancelResetArm()
			cancelResetArm = nil
		}
	}

	ui.OnCleanup(func() {
		stopTick()
		stopResetArm()
	})

	// Keep modeIdx synced with external Mode signal without feedback loops.
	if opts.Mode != nil {
		firstMode := true
		ui.Watch(opts.Mode, func(m, _ string) {
			if firstMode {
				firstMode = false
				return
			}
			want := modeToIdx(m)
			if modeIdx.Peek() != want {
				modeIdx.Set(want)
			}
		})
	}

	firstSeg := true
	ui.Watch(modeIdx.Get, func(idx, prev int) {
		if firstSeg {
			firstSeg = false
			return
		}
		if idx == prev {
			return
		}
		resetArmed.Set(false)
		stopResetArm()
		nextMode := idxToMode(idx)
		if opts.Mode == nil || ui.Untrack(opts.Mode) != nextMode {
			if opts.OnModeChange != nil {
				opts.OnModeChange(nextMode)
			}
		}
	})

	// Decode QR PNG only when the raw bytes actually change.
	if opts.PairingQRPng != nil {
		ui.Watch(func() string {
			return string(opts.PairingQRPng())
		}, func(raw, _ string) {
			if raw == "" {
				qrImg.Set(nil)
				return
			}
			bmp, err := ui.DecodeBitmap([]byte(raw))
			if err != nil {
				qrImg.Set(nil)
				return
			}
			qrImg.Set(bmp.Pixelated())
		})
	}

	// Conditional 1s countdown ticker active ONLY while PairingActive() is true.
	calcRemaining := func() int {
		if opts.PairingExpiresAt == nil {
			return 0
		}
		exp := ui.Untrack(opts.PairingExpiresAt)
		if exp <= 0 {
			return 0
		}
		rem := time.Until(time.UnixMilli(exp))
		// Use context clock when available for deterministic testing.
		if now := c.Now(); !now.IsZero() {
			rem = time.UnixMilli(exp).Sub(now)
		}
		sec := int((rem + 999*time.Millisecond) / time.Second)
		if sec < 0 {
			return 0
		}
		return sec
	}

	var scheduleTick func()
	scheduleTick = func() {
		stopTick()
		if opts.PairingActive == nil || !ui.Untrack(opts.PairingActive) {
			remainingSec.Set(0)
			return
		}
		sec := calcRemaining()
		remainingSec.Set(sec)
		if sec <= 0 {
			return
		}
		cancelTick = c.After(time.Second, func() {
			cancelTick = nil
			scheduleTick()
		})
	}

	if opts.PairingActive != nil || opts.PairingExpiresAt != nil {
		ui.Watch(func() int64 {
			active := opts.PairingActive != nil && opts.PairingActive()
			if !active {
				return -1
			}
			if opts.PairingExpiresAt != nil {
				return opts.PairingExpiresAt()
			}
			return 0
		}, func(state, _ int64) {
			if state < 0 {
				stopTick()
				remainingSec.Set(0)
				return
			}
			scheduleTick()
		})
	}

	isPairingActive := func() bool {
		return opts.PairingActive != nil && opts.PairingActive()
	}
	pairingErr := func() string {
		if opts.PairingError == nil {
			return ""
		}
		return strings.TrimSpace(opts.PairingError())
	}
	pairingStatus := func() string {
		if opts.PairingStatus == nil {
			return ""
		}
		return strings.TrimSpace(opts.PairingStatus())
	}
	readClipboard := func() string {
		if opts.OnReadClipboard != nil {
			return strings.TrimSpace(opts.OnReadClipboard())
		}
		return strings.TrimSpace(mygo.Clipboard.ReadText())
	}

	root := ui.Column().Style(
		s.Width(s.Fill),
		s.Gap(14),
	)

	root.Children(func() {
		// Header row with binding badge.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icons.Line("shield-check")).Style(s.Size(16), s.TextColor(theme.C.TextSecondary), s.Shrink(0))
			ui.Text("砺儒云密钥").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(theme.C.TextPrimary), s.Grow(1))
			ui.Dynamic(func() {
				if opts.Bound != nil && opts.Bound() {
					if modeIdx.Get() == 1 {
						StatusBadge("已绑定 · 独立模式", "shield-check", BadgeSuccess)
					} else {
						StatusBadge("已绑定 · 双端同步", "shield-check", BadgeSuccess)
					}
				} else {
					StatusBadge("未绑定", "lock", BadgeNeutral)
				}
			})
		})

		// Top segmented mode switch.
		IconSegmented(modeIdx, "砺儒云绑定模式", []IconTabItem{
			{ID: domain.MoodleModeMobileSync, Icon: "sparkle", Label: "双端同步（推荐）", ShowLabel: true},
			{ID: domain.MoodleModeStandalone, Icon: "monitor", Label: "仅电脑端独立", ShowLabel: true},
		})

		// Mode 1: Mobile LAN QR Sync + collapsible manual fallback.
		ui.Show(func() bool { return modeIdx.Get() == 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12)).Children(func() {
				// Primary QR hero card.
				ui.Column().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Gap(12),
					s.Padding(16),
					s.Radius(theme.RadiusMD),
					s.Background(theme.C.StackSurface1),
					s.BorderWidth(1),
					s.BorderColor(theme.C.HairlineSoft),
				).Children(func() {
					// Crisp 196x196 white quiet-zone frame.
					ui.Box().Style(
						s.Size(196),
						s.Padding(10),
						s.Radius(theme.RadiusMD),
						s.Background(s.RGB(255, 255, 255)),
						s.BorderWidth(1),
						s.BorderColor(theme.C.CardStroke),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Overflow(s.Clip),
					).Children(func() {
						ui.Show(func() bool { return isPairingActive() && qrImg.Get() != nil }, func() {
							ui.Image(qrImg.Get).
								Fit(ui.Contain).
								Style(s.Width(s.Fill), s.Height(s.Fill))
						}, func() {
							ui.Column().Style(s.Align(s.Center), s.Gap(8), s.Padding(12)).Children(func() {
								ui.Icon(icons.Line("key-round")).Style(s.Size(28), s.TextColor(theme.LightPalette.TextTertiary))
								ui.Text(func() string {
									if isPairingActive() {
										return "正在生成二维码..."
									}
									return "点击下方生成同步二维码"
								}).Style(
									s.FontSize(12),
									s.TextColor(theme.LightPalette.TextSecondary),
									s.TextAlign(s.Center),
								)
							})
						})
					})

					// Live countdown & status line while active.
					ui.Show(isPairingActive, func() {
						ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
							ui.Text(func() string {
								sec := remainingSec.Get()
								if sec > 0 {
									return fmt.Sprintf("有效剩余 %d 秒", sec)
								}
								return "二维码已过期，请刷新"
							}).Style(
								s.FontSize(12.5),
								s.FontWeight(s.Medium),
								s.TextColor(theme.C.TextPrimary),
								theme.Tabular(),
							)
							ui.Show(func() bool { return pairingStatus() != "" }, func() {
								ui.Text(pairingStatus).Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary))
							})
						})
					})

					// Action buttons.
					ui.Show(isPairingActive, func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							Button("刷新二维码", ButtonOptions{
								Variant: VariantSecondary,
								Size:    SizeSM,
								Icon:    "rotate-cw",
							}, func() {
								if opts.OnStartPairing != nil {
									opts.OnStartPairing()
								}
							})
							Button("取消", ButtonOptions{
								Variant: VariantGhost,
								Size:    SizeSM,
							}, func() {
								if opts.OnStopPairing != nil {
									opts.OnStopPairing()
								}
							})
						})
					}, func() {
						Button("生成同步二维码", ButtonOptions{
							Variant: VariantPrimary,
							Size:    SizeMD,
							Icon:    "sparkle",
						}, func() {
							if opts.OnStartPairing != nil {
								opts.OnStartPairing()
							}
						})
					})

					// Single-line instruction.
					ui.Text("手机打开 ScnuJw「我的 → 砺儒云绑定 → 扫码对齐电脑端」").Style(
						s.FontSize(12),
						s.TextColor(theme.C.TextSecondary),
						s.TextAlign(s.Center),
					)
				})

				// Error notice if present.
				ui.Show(func() bool { return pairingErr() != "" }, func() {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Align(s.Center),
						s.Gap(8),
						s.Padding(10, 12),
						s.Radius(theme.RadiusSM),
						s.Background(theme.C.Danger.Alpha(0.10)),
					).Children(func() {
						ui.Icon(icons.Line("circle-alert")).Style(s.Size(15), s.TextColor(theme.C.Danger), s.Shrink(0))
						ui.Text(pairingErr).Style(s.FontSize(12), s.TextColor(theme.C.Danger), s.Grow(1))
					})
				})

				// Collapsible manual 32-char fallback disclosure.
				ui.Column().Style(
					s.Width(s.Fill),
					s.Radius(theme.RadiusMD),
					s.Background(theme.C.StackSurface1),
					s.BorderWidth(1),
					s.BorderColor(theme.C.HairlineSoft),
					s.Overflow(s.Clip),
				).Children(func() {
					ui.Row().
						Role(ui.RoleButton).
						Focusable().
						Label("无法扫码？手动粘贴 32 位密钥").
						OnClick(func() { manualOpen.Set(!manualOpen.Peek()) }).
						Style(
							s.Width(s.Fill),
							s.Align(s.Center),
							s.Justify(s.SpaceBetween),
							s.Padding(10, 14),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(theme.C.GlassControl)),
							ui.Animate(motion.CardHover()),
						).Children(func() {
						ui.Text("无法扫码？手动粘贴 32 位密钥").Style(
							s.FontSize(12.5),
							s.FontWeight(s.Medium),
							s.TextColor(theme.C.TextSecondary),
						)
						ui.Show(manualOpen.Get, func() {
							ui.Icon(icons.Line("chevron-up")).Style(s.Size(15), s.TextColor(theme.C.TextTertiary))
						}, func() {
							ui.Icon(icons.Line("chevron-down")).Style(s.Size(15), s.TextColor(theme.C.TextTertiary))
						})
					})

					ui.Show(manualOpen.Get, func() {
						ui.Column().Style(
							s.Width(s.Fill),
							s.Padding(0, 14, 14, 14),
							s.Gap(10),
						).Children(func() {
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.TextInput(draft).
									Password(true).
									Placeholder("粘贴手机端 32 位十六进制密钥").
									Label("手机端 wstoken 输入框").
									Style(s.Grow(1), s.MinWidth(0))

								Button("粘贴", ButtonOptions{
									Variant: VariantSecondary,
									Size:    SizeSM,
									Icon:    "copy",
								}, func() {
									if text := readClipboard(); text != "" {
										draft.Set(text)
									}
								})

								Button("绑定", ButtonOptions{
									Variant: VariantPrimary,
									Size:    SizeSM,
									Icon:    "check",
								}, func() {
									raw := strings.TrimSpace(draft.Peek())
									draft.Set("")
									if opts.OnSubmitManual != nil {
										opts.OnSubmitManual(raw)
									}
								})
							})

							ui.Text(func() string {
								return fmt.Sprintf("当前输入长度：%d / 32", len([]rune(strings.TrimSpace(draft.Get()))))
							}).Style(s.FontSize(11), s.TextColor(theme.C.TextTertiary), theme.Tabular())
						})
					})
				})
			})
		})

		// Mode 2: Standalone desktop token acquisition.
		ui.Show(func() bool { return modeIdx.Get() == 1 }, func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Gap(12),
				s.Padding(14, 16),
				s.Radius(theme.RadiusMD),
				s.Background(theme.C.StackSurface1),
				s.BorderWidth(1),
				s.BorderColor(theme.C.HairlineSoft),
			).Children(func() {
				// Concise warning banner.
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Start),
					s.Gap(8),
					s.Padding(10, 12),
					s.Radius(theme.RadiusSM),
					s.Background(theme.C.UrgentAccent.Alpha(0.10)),
				).Children(func() {
					ui.Icon(icons.Line("triangle-alert")).Style(s.Size(15), s.TextColor(theme.C.UrgentAccent), s.Shrink(0), s.MarginTop(2))
					ui.Text("独立获取会使用电脑端单独令牌；若手机也在用，可能互相顶掉会话。").Style(
						s.FontSize(12),
						s.LineHeight(1.45),
						s.TextColor(theme.C.TextPrimary),
						s.Grow(1),
					)
				})

				// Primary non-destructive fetch button.
				Button("尝试无损获取", ButtonOptions{
					Variant:   VariantPrimary,
					Size:      SizeMD,
					Icon:      "shield-check",
					FullWidth: true,
				}, func() {
					resetArmed.Set(false)
					stopResetArm()
					if opts.OnFetchDirect != nil {
						opts.OnFetchDirect()
					}
				})

				// Secondary two-step guarded reset action.
				ui.Show(resetArmed.Get, func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						Button("确认重置（会使旧设备密钥失效）", ButtonOptions{
							Variant:   VariantSecondary,
							Size:      SizeSM,
							Icon:      "triangle-alert",
							FullWidth: true,
						}, func() {
							resetArmed.Set(false)
							stopResetArm()
							if opts.OnResetExplicit != nil {
								opts.OnResetExplicit()
							}
						}).Style(
							s.Grow(1),
							s.TextColor(theme.C.Danger),
							s.BorderColor(theme.C.Danger.Alpha(0.45)),
						)

						Button("取消", ButtonOptions{
							Variant: VariantGhost,
							Size:    SizeSM,
						}, func() {
							resetArmed.Set(false)
							stopResetArm()
						})
					})
				}, func() {
					Button("重置并生成新密钥", ButtonOptions{
						Variant:   VariantSecondary,
						Size:      SizeSM,
						Icon:      "rotate-cw",
						FullWidth: true,
					}, func() {
						resetArmed.Set(true)
						stopResetArm()
						cancelResetArm = c.After(6*time.Second, func() {
							cancelResetArm = nil
							resetArmed.Set(false)
						})
					})
				})

				ui.Show(func() bool { return pairingStatus() != "" }, func() {
					ui.Text(pairingStatus).Style(s.FontSize(12), s.TextColor(theme.C.TextSecondary))
				})
				ui.Show(func() bool { return pairingErr() != "" }, func() {
					ui.Text(pairingErr).Style(s.FontSize(12), s.TextColor(theme.C.Danger))
				})
			})
		})
	})

	return root
}
