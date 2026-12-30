package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/agentcfg"
	"github.com/azurenigmas/scnujw/desktop/internal/core/cert"
	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/core/pairing"
	"github.com/azurenigmas/scnujw/desktop/internal/core/session"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/platform"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin/moodlemcp"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/pages"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const academicCacheTTL = 24 * time.Hour

func (a *App) buildActions() pages.Actions {
	return pages.Actions{
		OnLogin:              a.loginAsync,
		OnLogout:             a.logoutAsync,
		OnSyncAll:            a.syncAllAsync,
		OnSyncMoodle:         a.syncMoodleAsync,
		OnExportSchedulePDF:  a.exportSchedulePDFAsync,
		OnSetTermStartDate:   a.setTermStartDate,
		OnResetTermStartDate: a.resetTermStartDate,

		OnStartLanPairing:          a.startLanPairingAsync,
		OnStopLanPairing:           a.stopLanPairing,
		OnFetchMoodleTokenDirect:   a.fetchMoodleTokenDirectAsync,
		OnResetMoodleTokenExplicit: a.resetMoodleTokenExplicitAsync,
		OnSetMoodleTokenMode:       a.setMoodleTokenMode,

		OnDownloadMoodleFile:   a.downloadMoodleFileAsync,
		OnSelectTimetableTerm:  a.selectTimetableTermAsync,
		OnRefreshTimetableTerm: a.forceRefreshTimetableTermAsync,
		OnSelectTerm:           a.selectTermAsync,
		OnForceRefreshTerm:   a.forceRefreshTermAsync,
		OnLoadGradeDetail:    a.loadGradeDetailAsync,

		OnEnsureToolsTabLoaded: a.ensureToolsTabLoaded,
		OnRefreshAcademic:      a.refreshAcademicAsync,
		OnRefreshCert:          a.refreshCertAsync,
		OnPreviewCert:          a.previewCertAsync,
		OnPreviewPrintDoc:      a.previewPrintDocAsync,
		OnDownloadCert:         a.downloadCertAsync,
		OnRefreshTextbooks:     a.refreshTextbooksAsync,
		OnRefreshInbox:         a.refreshInboxAsync,
		OnMarkMessageSeen:      a.markMessageSeenAsync,
		OnMarkFilteredSeen:     a.markFilteredSeenAsync,

		OnRefreshEval:    a.refreshEvalAsync,
		OnOpenEvalForm:   a.openEvalFormAsync,
		OnSaveEvalForm:   a.saveEvalFormAsync,
		OnSubmitEvalForm: a.submitEvalFormAsync,

		OnTogglePlugin:     a.togglePluginAsync,
		OnConfigurePlugin:  a.configurePluginAsync,
		OnRefreshPlugin:    a.refreshPluginAsync,
		OnSaveMoodleToken:  a.saveMoodleTokenAsync,
		OnClearPluginAudit: a.clearPluginAuditAsync,

		OnDetectAgents:     a.detectAgentsAsync,
		OnImportAgent:      a.importAgentAsync,
		OnRemoveAgent:      a.removeAgentAsync,
		OnCopyGenericJSON:  a.copyGenericJSON,
		OnCopyGenericTOML:  a.copyGenericTOML,
		OnExportDoubaoPack: a.exportDoubaoPackAsync,
		OnCopyDoubaoPrompt: a.copyDoubaoPrompt,
		OnCopyText:         a.copyText,

		OnUpdateSettings:   a.updateSettings,
		OnToggleWindowMode: a.toggleWindowMode,
		OnSetWindowMode:    a.setWindowMode,
		OnGetMoodleToken: func() string {
			return a.vault.MoodleWsToken()
		},
		OnOpenExternal: func(rawURL string) {
			if strings.HasPrefix(rawURL, "https://") || strings.HasPrefix(rawURL, "http://") {
				_ = mygo.Shell.OpenExternal(rawURL)
			}
		},
		OnNavigate: func(route domain.Route) {
			a.state.Route.Set(route)
		},
		OnOpenInspector:  a.openInspector,
		OnCloseInspector: a.closeInspector,
		OnToast:          a.toast,
		OnToastAction:    a.toastAction,
		OnMinimizeToTray: func() {
			if a.mainWin != nil {
				a.mainWin.Hide()
			}
		},
		OnShowMainWindow: a.showMainWindow,
		OnQuit:           a.quitApp,
	}
}

// FriendlyError converts technical errors into concise user-facing Chinese messages.
func FriendlyError(err error) string {
	if err == nil {
		return ""
	}
	var se *session.SessionExpiredError
	if errors.As(err, &se) {
		return se.Message
	}
	msg := strings.TrimSpace(err.Error())
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "timeout") || strings.Contains(low, "deadline exceeded"):
		return "请求超时，请检查网络连接"
	case strings.Contains(low, "no such host") || strings.Contains(low, "dial tcp") || strings.Contains(low, "connection refused"):
		return "无法连接到学校服务，请检查网络"
	case strings.Contains(low, "http 5") || strings.Contains(low, "502") || strings.Contains(low, "503"):
		return "学校服务暂时不可用，请稍后重试"
	case strings.Contains(low, "http 401") || strings.Contains(low, "http 403"):
		return "登录状态已失效或无权访问，请重新登录"
	case strings.Contains(msg, "验证码") || strings.Contains(msg, "密码错误") || strings.Contains(msg, "账号"):
		return msg
	case len([]rune(msg)) > 80:
		return "操作失败，请稍后重试"
	default:
		return msg
	}
}

// ---------------------------------------------------------------- Session Guards

func (a *App) resetSessionGuards() {
	a.guardMu.Lock()
	a.loadedTextbookTerms = make(map[string]bool)
	a.loadedHistTerms = make(map[string]bool)
	a.loadedTimetableTerms = make(map[string]bool)
	a.certLoaded = false
	a.evalLoaded = false
	a.guardMu.Unlock()
}

func (a *App) isTimetableTermLoaded(key string) bool {
	a.guardMu.Lock()
	defer a.guardMu.Unlock()
	return a.loadedTimetableTerms[key]
}

func (a *App) markTimetableTermLoaded(key string) {
	a.guardMu.Lock()
	if a.loadedTimetableTerms == nil {
		a.loadedTimetableTerms = make(map[string]bool)
	}
	a.loadedTimetableTerms[key] = true
	a.guardMu.Unlock()
}

func (a *App) isHistTermLoaded(key string) bool {
	a.guardMu.Lock()
	defer a.guardMu.Unlock()
	return a.loadedHistTerms[key]
}

func (a *App) markHistTermLoaded(key string) {
	a.guardMu.Lock()
	if a.loadedHistTerms == nil {
		a.loadedHistTerms = make(map[string]bool)
	}
	a.loadedHistTerms[key] = true
	a.guardMu.Unlock()
}

func (a *App) isTextbookTermLoaded(key string) bool {
	a.guardMu.Lock()
	defer a.guardMu.Unlock()
	return a.loadedTextbookTerms[key]
}

func (a *App) markTextbookTermLoaded(key string) {
	a.guardMu.Lock()
	if a.loadedTextbookTerms == nil {
		a.loadedTextbookTerms = make(map[string]bool)
	}
	a.loadedTextbookTerms[key] = true
	a.guardMu.Unlock()
}

func (a *App) isCertLoaded() bool {
	a.guardMu.Lock()
	defer a.guardMu.Unlock()
	return a.certLoaded
}

func (a *App) markCertLoaded() {
	a.guardMu.Lock()
	a.certLoaded = true
	a.guardMu.Unlock()
}

func (a *App) isEvalLoaded() bool {
	a.guardMu.Lock()
	defer a.guardMu.Unlock()
	return a.evalLoaded
}

func (a *App) markEvalLoaded() {
	a.guardMu.Lock()
	a.evalLoaded = true
	a.guardMu.Unlock()
}

// ---------------------------------------------------------------- Auth & Sync

func (a *App) loginAsync(account, password string) {
	a.state.AuthLoading.Set(true)
	a.state.AuthError.Set("")
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
		defer cancel()

		if err := a.session.LoginJwxtViaSSO(ctx, account, password, false); err != nil {
			a.log.Warn("login failed", "err", err)
			msg := FriendlyError(err)
			a.runUI(func() {
				a.state.AuthLoading.Set(false)
				a.state.AuthError.Set(msg)
			})
			return
		}

		// Clear auth circuit breaker and restart scheduler on clean login.
		a.resetSessionGuards()
		a.syncEngine.ResetBackoff()
		a.syncEngine.StartScheduler(a.ctx, a.state.Settings.Peek().SyncIntervalMin, func(outcome domain.SyncOutcome) {
			a.handleSyncOutcome(outcome, false)
		})

		a.runUI(func() {
			a.state.AuthLoading.Set(false)
			a.state.AuthBrokenReason.Set("")
			a.state.LoggedIn.Set(true)
			a.state.StudentID.Set(account)
			a.state.MoodleTokenBound.Set(a.vault.MoodleWsToken() != "")
			a.state.Route.Set(domain.RouteTimetable)
			a.updateSettings(func(cfg *domain.Settings) {
				cfg.AuthBrokenReason = ""
			})
		})
		a.loadFromStore()
		a.syncAllAsync()
		a.refreshPluginAsync(moodlemcp.PluginID)
	}()
}

func (a *App) logoutAsync() {
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
		defer cancel()

		a.stopLanPairingServer()
		a.syncEngine.StopScheduler()
		a.resetSessionGuards()
		_ = a.session.Logout()
		_ = a.vault.Clear()
		a.certAPI.Clear()
		_ = a.store.ClearUserData(ctx)

		a.runUI(func() {
			a.updateSettings(func(cfg *domain.Settings) {
				cfg.AuthBrokenReason = ""
				cfg.LastSyncAt = 0
				cfg.LastBgSyncAt = 0
				cfg.LastBgSyncSummary = ""
				cfg.AcademicFetchedAt = 0
			})
			resetStateOnLogout(a.state)
			a.toast("已退出登录并清空本地凭证")
		})
	}()
}

// resetStateOnLogout resets all user-scoped reactive UI signals to a clean logged-out baseline.
func resetStateOnLogout(st *pages.State) {
	if st == nil {
		return
	}
	st.LoggedIn.Set(false)
	st.StudentID.Set("")
	st.StudentName.Set("")
	st.AuthLoading.Set(false)
	st.AuthError.Set("")
	st.AuthBrokenReason.Set("")
	st.Syncing.Set(false)
	st.LastSyncText.Set("")
	st.UnreadCount.Set(0)
	st.HubSubPage.Set("")
	st.InspectorOpen.Set(false)

	st.Courses.Set(nil)
	if st.TimetableCourses != nil {
		st.TimetableCourses.Set(nil)
	}
	if st.TimetableLoading != nil {
		st.TimetableLoading.Set(false)
	}
	if st.TimetableError != nil {
		st.TimetableError.Set("")
	}
	st.TimetableTerm.Set(jwxt.CurrentTerm(time.Now()))
	st.SelectedCourse.Set(nil)

	st.MoodleCourses.Set(nil)
	st.MoodleSelectedCourseID.Set(0)
	st.Assignments.Set(nil)
	st.Announcements.Set(nil)
	st.Quizzes.Set(nil)
	st.MoodleFiles.Set(nil)
	st.MoodleErrors.Set(map[string]string{})
	st.SelectedAssignment.Set(nil)
	st.DownloadingID.Set("")
	st.PairingActive.Set(false)
	st.PairingQRPng.Set(nil)
	st.PairingExpiresAt.Set(0)
	st.PairingStatus.Set("")
	st.PairingError.Set("")

	st.TermLoading.Set(false)
	st.Grades.Set(nil)
	st.SecondClassGrades.Set(nil)
	st.Exams.Set(nil)
	st.SelectedGrade.Set(nil)
	st.GradeDetails.Set(nil)
	st.GradeDetailLoading.Set(false)

	st.AcademicOverview.Set(nil)
	st.CurriculumNodes.Set(nil)
	st.CurriculumCourses.Set(nil)
	st.AcademicLoading.Set(false)
	st.AcademicError.Set("")

	st.CertTypes.Set(nil)
	st.CertRecords.Set(nil)
	st.PrintDocs.Set(nil)
	st.CertPreviewBytes.Set(nil)
	st.CertPreviewTitle.Set("")
	st.CertLoading.Set(false)
	st.CertError.Set("")

	st.Textbooks.Set(nil)
	st.TextbookLoading.Set(false)

	st.Messages.Set(nil)
	st.FilteredCourses.Set(nil)

	st.EvalCourses.Set(nil)
	st.EvalStats.Set(domain.EvalStats{})
	st.SelectedEvalCourse.Set(nil)
	st.EvalForm.Set(nil)
	st.EvalLoading.Set(false)
	st.EvalError.Set("")

	st.MoodleTokenBound.Set(false)
	st.MoodleTokenBusy.Set(false)
	st.DoubaoExporting.Set(false)
	st.Route.Set(domain.RouteLogin)
}

func (a *App) syncAllAsync() {
	a.runUI(func() {
		if a.state.Syncing.Peek() {
			return
		}
		a.state.Syncing.Set(true)
		go func() {
			ctx, cancel := context.WithTimeout(a.ctx, 90*time.Second)
			defer cancel()
			outcome := a.syncEngine.SyncAll(ctx)
			// Also refresh the user's selected grades/exams term when viewing a past term.
			sel := a.state.SelectedTerm.Peek()
			cur := jwxt.CurrentTerm(time.Now())
			if sel.XNM != "" && sel.XQM != "" && sel != cur && !outcome.AuthRequiresUserAction {
				if grades, err := a.jwxtAPI.FetchGrades(ctx, sel); err == nil {
					_ = a.store.ReplaceGrades(ctx, sel.XNM, sel.XQM, grades)
				}
				if exams, err := a.jwxtAPI.FetchExams(ctx, sel); err == nil {
					_ = a.store.ReplaceExams(ctx, sel.XNM, sel.XQM, exams)
				}
				a.markHistTermLoaded(jwxt.TermKey(sel))
			}
			ttTerm := a.state.TimetableTerm.Peek()
			if ttTerm.XNM != "" && ttTerm.XQM != "" && ttTerm != cur && !outcome.AuthRequiresUserAction {
				if courses, err := a.jwxtAPI.FetchTimetable(ctx, ttTerm.XNM, ttTerm.XQM); err == nil {
					if len(courses) > 0 {
						_ = a.store.ReplaceCourses(ctx, ttTerm.XNM, ttTerm.XQM, courses)
					}
					a.markTimetableTermLoaded(jwxt.TermKey(ttTerm))
				}
			}
			a.handleSyncOutcome(outcome, true)
		}()
	})
}

func (a *App) syncMoodleAsync() {
	a.runUI(func() {
		if a.state.Syncing.Peek() {
			return
		}
		a.state.Syncing.Set(true)
		go func() {
			ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
			defer cancel()
			diff, err := a.moodleRepo.Refresh(ctx)
			a.loadFromStore()

			errs := make(map[string]string)
			if err != nil {
				errs["moodle"] = FriendlyError(err)
			}
			for sec, msg := range a.moodleRepo.SectionErrors() {
				if strings.TrimSpace(msg) != "" {
					errs[string(sec)] = msg
				}
			}

			a.runUI(func() {
				a.state.Syncing.Set(false)
				a.state.MoodleErrors.Set(errs)
				if err != nil {
					a.toast(FriendlyError(err))
					return
				}
				a.state.LastSyncText.Set(time.Now().Format("15:04"))
				a.toast("砺儒云已同步")
			})
			if err == nil && !diff.IsEmpty() {
				_ = a.notifier.DispatchDiff(ctx, diff, a.state.Settings.Peek())
			}
		}()
	})
}

func bgSyncSummary(outcome domain.SyncOutcome) string {
	switch {
	case outcome.AuthRequiresUserAction:
		return "需重登"
	case len(outcome.Failures) > 0:
		return "部分失败"
	default:
		return "正常"
	}
}

func (a *App) handleSyncOutcome(outcome domain.SyncOutcome, userTriggered bool) {
	a.loadFromStore()

	syncedAt := outcome.SyncedAt
	if syncedAt.IsZero() {
		syncedAt = time.Now()
	}
	syncedMs := syncedAt.UnixMilli()

	errs := make(map[string]string, len(outcome.Failures)+2)
	for k, v := range outcome.Failures {
		errs[k] = v
	}
	if a.moodleRepo != nil {
		for sec, msg := range a.moodleRepo.SectionErrors() {
			if strings.TrimSpace(msg) != "" {
				errs[string(sec)] = msg
			}
		}
	}

	var authReason string
	if outcome.AuthRequiresUserAction {
		authReason = strings.TrimSpace(outcome.AuthMessage)
		if authReason != "" {
			authReason = FriendlyError(errors.New(authReason))
		}
		if authReason == "" {
			authReason = "统一认证会话已失效，请重新登录"
		}
	}

	a.runUI(func() {
		a.state.Syncing.Set(false)
		a.state.LastSyncText.Set(syncedAt.Format("15:04"))
		a.state.MoodleErrors.Set(errs)

		a.updateSettings(func(cfg *domain.Settings) {
			cfg.LastSyncAt = syncedMs
			if !userTriggered {
				cfg.LastBgSyncAt = syncedMs
				cfg.LastBgSyncSummary = bgSyncSummary(outcome)
			}
			if outcome.AuthRequiresUserAction {
				cfg.AuthBrokenReason = authReason
			} else if len(outcome.Failures) == 0 {
				cfg.AuthBrokenReason = ""
			}
		})

		if outcome.AuthRequiresUserAction {
			a.state.AuthBrokenReason.Set(authReason)
		} else if len(outcome.Failures) == 0 {
			a.state.AuthBrokenReason.Set("")
		}

		if userTriggered {
			if outcome.AuthRequiresUserAction {
				a.toast("登录状态已失效，请重新登录")
			} else if len(outcome.Failures) > 0 {
				a.toast(fmt.Sprintf("同步完成，%d 个模块失败", len(outcome.Failures)))
			} else {
				a.toast("同步完成")
			}
		}
	})

	// Silently refresh academic progress when new grades arrive or overview has never been cached.
	if !outcome.AuthRequiresUserAction && (outcome.AcademicStale || a.state.AcademicOverview.Peek() == nil) {
		if !a.state.AcademicLoading.Peek() {
			a.refreshAcademicAsync()
		}
	}

	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	if outcome.AuthRequiresUserAction {
		_ = a.notifier.NotifyAuthExpired(ctx, outcome.AuthMessage)
	}
	if !outcome.Diff.IsEmpty() {
		_ = a.notifier.DispatchDiff(ctx, outcome.Diff, a.state.Settings.Peek())
	}
}

// ---------------------------------------------------------------- Term Start & Export

func (a *App) setTermStartDate(term domain.Term, monday time.Time) {
	if term.XNM == "" || term.XQM == "" {
		term = jwxt.CurrentTerm(time.Now())
	}
	key := jwxt.TermStartStorageKey(term)
	dateStr := jwxt.MondayOf(monday).Format("2006-01-02")

	a.updateSettings(func(cfg *domain.Settings) {
		next := make(map[string]string, len(cfg.TermStartDates)+1)
		for k, v := range cfg.TermStartDates {
			next[k] = v
		}
		next[key] = dateStr
		cfg.TermStartDates = next
		cfg.TermStartDate = ""
	})

	tw := a.todayWeek()
	a.state.TodayWeek.Set(tw)
	a.state.CurrentWeek.Set(tw)
	a.toast(fmt.Sprintf("已校准开学日期，本周为第 %d 周", tw))
}

func (a *App) resetTermStartDate(term domain.Term) {
	if term.XNM == "" || term.XQM == "" {
		term = jwxt.CurrentTerm(time.Now())
	}
	key := jwxt.TermStartStorageKey(term)

	a.updateSettings(func(cfg *domain.Settings) {
		next := make(map[string]string, len(cfg.TermStartDates))
		for k, v := range cfg.TermStartDates {
			if k != key {
				next[k] = v
			}
		}
		cfg.TermStartDates = next
		cfg.TermStartDate = ""
	})

	tw := a.todayWeek()
	a.state.TodayWeek.Set(tw)
	a.state.CurrentWeek.Set(tw)
	a.toast(fmt.Sprintf("已恢复默认开学日期，本周为第 %d 周", tw))
}

func (a *App) exportSchedulePDFAsync() {
	term := a.state.TimetableTerm.Peek()
	if term.XNM == "" {
		term = jwxt.CurrentTerm(time.Now())
	}
	go func() {
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.mainWin,
			Title:       "导出课表 PDF",
			DefaultPath: filepath.Join(a.paths.Downloads, fmt.Sprintf("SCNU课表_%s-%s.pdf", term.XNM, term.XQM)),
			Filters:     []mygo.FileFilter{{Name: "PDF", Extensions: []string{"pdf"}}},
		})
		if err != nil || dest == "" {
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
		defer cancel()
		data, err := a.jwxtAPI.FetchSchedulePDF(ctx, term.XNM, term.XQM)
		if err != nil {
			a.runUI(func() { a.toast(FriendlyError(err)) })
			return
		}
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			a.runUI(func() { a.toast("保存 PDF 失败") })
			return
		}
		a.runUI(func() { a.toast("课表 PDF 已保存") })
	}()
}

func (a *App) downloadMoodleFileAsync(fileURL, fileName string) {
	if fileURL == "" {
		return
	}
	go func() {
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.mainWin,
			Title:       "下载课件",
			DefaultPath: filepath.Join(a.paths.Downloads, fileName),
		})
		if err != nil || dest == "" {
			return
		}
		a.runUI(func() { a.state.DownloadingID.Set(fileURL) })
		defer a.runUI(func() { a.state.DownloadingID.Set("") })

		ctx, cancel := context.WithTimeout(a.ctx, 120*time.Second)
		defer cancel()
		if err := a.moodleAPI.DownloadFile(ctx, fileURL, dest, nil); err != nil {
			a.runUI(func() { a.toast("下载失败：" + FriendlyError(err)) })
			return
		}
		a.runUI(func() { a.toast("已下载 " + fileName) })
	}()
}

// ---------------------------------------------------------------- LAN Pairing & Moodle Token

func (a *App) stopLanPairingServer() {
	a.pairingMu.Lock()
	a.pairingGen++
	srv := a.pairingSrv
	a.pairingSrv = nil
	a.pairingMu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

func (a *App) stopLanPairing() {
	a.stopLanPairingServer()
	a.runUI(func() {
		a.state.PairingActive.Set(false)
		a.state.PairingQRPng.Set(nil)
		a.state.PairingExpiresAt.Set(0)
		a.state.PairingStatus.Set("")
		a.state.PairingError.Set("")
	})
}

func (a *App) startLanPairingAsync() {
	a.pairingMu.Lock()
	a.pairingGen++
	gen := a.pairingGen
	oldSrv := a.pairingSrv
	a.pairingSrv = nil
	a.pairingMu.Unlock()
	if oldSrv != nil {
		_ = oldSrv.Close()
	}

	a.runUI(func() {
		a.state.PairingActive.Set(true)
		a.state.PairingQRPng.Set(nil)
		a.state.PairingExpiresAt.Set(0)
		a.state.PairingStatus.Set("正在启动局域网配对服务...")
		a.state.PairingError.Set("")
	})

	go func() {
		srv, info, err := pairing.Start(a.ctx, pairing.Config{
			ExpectedStudentID: a.vault.StudentID(),
			TTL:               90 * time.Second,
			ValidateToken: func(vctx context.Context, token string) error {
				_, fullName, verr := a.session.ValidateMoodleToken(vctx, token)
				if verr != nil {
					return verr
				}
				if fullName != "" {
					_ = a.vault.SetStudentName(fullName)
				}
				return nil
			},
			OnPaired: func(token string) {
				a.pairingMu.Lock()
				stale := a.pairingGen != gen
				if !stale {
					a.pairingSrv = nil
				}
				a.pairingMu.Unlock()
				if stale {
					return
				}
				_ = a.vault.SetMoodleWsToken(token)
				name := a.vault.StudentName()
				a.runUI(func() {
					a.state.PairingActive.Set(false)
					a.state.PairingQRPng.Set(nil)
					a.state.PairingExpiresAt.Set(0)
					a.state.PairingError.Set("")
					a.state.PairingStatus.Set("已完成双端同步")
					a.state.MoodleTokenBound.Set(true)
					if name != "" {
						a.state.StudentName.Set(name)
					}
					a.toast("已通过扫码对齐手机端砺儒云密钥")
					a.refreshPluginAsync(moodlemcp.PluginID)
					a.syncMoodleAsync()
				})
			},
			OnExpired: func() {
				a.pairingMu.Lock()
				stale := a.pairingGen != gen
				if !stale {
					a.pairingSrv = nil
				}
				a.pairingMu.Unlock()
				if stale {
					return
				}
				a.runUI(func() {
					a.state.PairingActive.Set(false)
					a.state.PairingQRPng.Set(nil)
					a.state.PairingExpiresAt.Set(0)
					a.state.PairingStatus.Set("二维码已过期，请重新生成")
				})
			},
		})
		if err != nil {
			a.runUI(func() {
				a.state.PairingActive.Set(false)
				a.state.PairingQRPng.Set(nil)
				a.state.PairingExpiresAt.Set(0)
				a.state.PairingStatus.Set("")
				a.state.PairingError.Set(FriendlyError(err))
			})
			return
		}

		a.pairingMu.Lock()
		if a.pairingGen != gen {
			a.pairingMu.Unlock()
			_ = srv.Close()
			return
		}
		a.pairingSrv = srv
		a.pairingMu.Unlock()

		a.runUI(func() {
			a.state.PairingActive.Set(true)
			a.state.PairingQRPng.Set(info.QRPng)
			a.state.PairingExpiresAt.Set(info.ExpiresAt.UnixMilli())
			a.state.PairingStatus.Set("等待手机扫码（" + info.LANIP + "）")
			a.state.PairingError.Set("")
		})
	}()
}

func (a *App) setMoodleTokenMode(mode string) {
	if mode != domain.MoodleModeStandalone {
		mode = domain.MoodleModeMobileSync
	}
	if mode != domain.MoodleModeMobileSync {
		a.stopLanPairing()
	}
	a.updateSettings(func(cfg *domain.Settings) {
		cfg.MoodleTokenMode = mode
	})
}

func (a *App) fetchMoodleTokenDirectAsync() {
	if a.state.MoodleTokenBusy.Peek() {
		return
	}
	a.state.MoodleTokenBusy.Set(true)
	a.state.PairingError.Set("")
	a.state.PairingStatus.Set("正在尝试免重置获取密钥...")

	go func() {
		defer a.runUI(func() { a.state.MoodleTokenBusy.Set(false) })
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
		defer cancel()

		tok, err := a.session.FetchMoodleTokenNonDestructive(ctx)
		if err != nil {
			msg := FriendlyError(err)
			a.runUI(func() {
				a.state.PairingStatus.Set("")
				a.state.PairingError.Set(msg)
				a.toast(msg)
			})
			return
		}
		if _, fullName, verr := a.session.ValidateMoodleToken(ctx, tok); verr == nil && fullName != "" {
			_ = a.vault.SetStudentName(fullName)
		}
		a.runUI(func() {
			a.state.MoodleTokenBound.Set(true)
			a.state.PairingError.Set("")
			a.state.PairingStatus.Set("已通过免重置方式获取密钥")
			a.toast("已获取砺儒云密钥，正在同步")
		})
		a.refreshPluginAsync(moodlemcp.PluginID)
		a.syncMoodleAsync()
	}()
}

func (a *App) resetMoodleTokenExplicitAsync() {
	if a.state.MoodleTokenBusy.Peek() {
		return
	}
	a.state.MoodleTokenBusy.Set(true)
	a.state.PairingError.Set("")
	a.state.PairingStatus.Set("正在重置并生成新密钥...")

	go func() {
		defer a.runUI(func() { a.state.MoodleTokenBusy.Set(false) })
		ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
		defer cancel()

		tok, err := a.session.ResetMoodleTokenExplicit(ctx)
		if err != nil {
			msg := FriendlyError(err)
			a.runUI(func() {
				a.state.PairingStatus.Set("")
				a.state.PairingError.Set(msg)
				a.toast(msg)
			})
			return
		}
		if _, fullName, verr := a.session.ValidateMoodleToken(ctx, tok); verr == nil && fullName != "" {
			_ = a.vault.SetStudentName(fullName)
		}
		a.runUI(func() {
			a.state.MoodleTokenBound.Set(true)
			a.state.PairingError.Set("")
			a.state.PairingStatus.Set("已生成新的独立密钥")
			a.toast("已重置砺儒云密钥，正在同步")
		})
		a.refreshPluginAsync(moodlemcp.PluginID)
		a.syncMoodleAsync()
	}()
}

// ---------------------------------------------------------------- Timetable Term Switching

func (a *App) selectTimetableTermAsync(term domain.Term) {
	a.loadTimetableTermAsync(term, false)
}

func (a *App) forceRefreshTimetableTermAsync(term domain.Term) {
	a.loadTimetableTermAsync(term, true)
}

func (a *App) loadTimetableTermAsync(term domain.Term, force bool) {
	if term.XNM == "" || term.XQM == "" {
		return
	}
	curTerm := jwxt.CurrentTerm(time.Now())
	a.state.TimetableTerm.Set(term)
	if a.state.TimetableError != nil {
		a.state.TimetableError.Set("")
	}
	if term == curTerm {
		a.state.CurrentWeek.Set(a.todayWeek())
	} else {
		a.state.CurrentWeek.Set(1)
	}

	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
		defer cancel()

		cached, _ := a.store.ListCourses(ctx, term.XNM, term.XQM)
		termKey := jwxt.TermKey(term)
		isCurrent := term == curTerm
		skipNetwork := !force && ((isCurrent && len(cached) > 0) || (!isCurrent && a.isTimetableTermLoaded(termKey)))

		a.runUI(func() {
			if a.state.TimetableTerm.Peek() != term {
				return
			}
			if isCurrent {
				a.state.Courses.Set(cached)
			} else if a.state.TimetableCourses != nil {
				a.state.TimetableCourses.Set(cached)
			}
			if a.state.TimetableLoading != nil {
				a.state.TimetableLoading.Set(!skipNetwork)
			}
		})
		if skipNetwork {
			return
		}

		_ = a.session.EnsureJwxtSessionAlive(ctx)
		fresh, err := a.jwxtAPI.FetchTimetable(ctx, term.XNM, term.XQM)
		if err == nil {
			if len(fresh) > 0 || len(cached) == 0 {
				_ = a.store.ReplaceCourses(ctx, term.XNM, term.XQM, fresh)
			} else {
				fresh = cached
			}
			a.markTimetableTermLoaded(termKey)
		}

		a.runUI(func() {
			if a.state.TimetableTerm.Peek() != term {
				return
			}
			if a.state.TimetableLoading != nil {
				a.state.TimetableLoading.Set(false)
			}
			if err != nil {
				msg := FriendlyError(err)
				if a.state.TimetableError != nil {
					a.state.TimetableError.Set(msg)
				}
				if force || len(cached) == 0 {
					a.toast(jwxt.TermShortLabel(term) + " 课表查询失败：" + msg)
				}
				return
			}
			if a.state.TimetableError != nil {
				a.state.TimetableError.Set("")
			}
			if isCurrent {
				a.state.Courses.Set(fresh)
			} else if a.state.TimetableCourses != nil {
				a.state.TimetableCourses.Set(fresh)
			}
			if force {
				if len(fresh) > 0 {
					a.toast(jwxt.TermShortLabel(term) + " 课表已更新")
				} else {
					a.toast(jwxt.TermShortLabel(term) + " 暂无课表")
				}
			}
		})
	}()
}

// ---------------------------------------------------------------- Grades & Terms

func (a *App) selectTermAsync(term domain.Term) {
	a.loadTermAsync(term, false)
}

func (a *App) forceRefreshTermAsync(term domain.Term) {
	a.loadTermAsync(term, true)
}

func (a *App) loadTermAsync(term domain.Term, force bool) {
	a.state.SelectedTerm.Set(term)
	a.updateSettings(func(cfg *domain.Settings) {
		cfg.ActiveXNM = term.XNM
		cfg.ActiveXQM = term.XQM
	})

	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
		defer cancel()

		// Step 1: immediately hydrate from local SQLite cache.
		cachedGrades, _ := a.store.ListGrades(ctx, term.XNM, term.XQM)
		cachedExams, _ := a.store.ListExams(ctx, term.XNM, term.XQM)
		cachedBooks, _ := a.store.ListTextbooks(ctx, term.XNM, term.XQM)

		curTerm := jwxt.CurrentTerm(time.Now())
		termKey := jwxt.TermKey(term)
		isHistorical := term != curTerm
		skipNetwork := !force && isHistorical && (len(cachedGrades) > 0 || len(cachedExams) > 0 || a.isHistTermLoaded(termKey))

		a.runUI(func() {
			if a.state.SelectedTerm.Peek() != term {
				return
			}
			a.state.Grades.Set(cachedGrades)
			a.state.Exams.Set(cachedExams)
			a.state.Textbooks.Set(cachedBooks)
			a.state.TermLoading.Set(!skipNetwork)
		})
		if skipNetwork {
			return
		}

		// Step 2: fetch live grades & exams from JWXT for the selected term.
		var freshGrades []domain.Grade
		var gradesErr error
		var freshExams []domain.Exam
		var examsErr error

		_ = a.session.EnsureJwxtSessionAlive(ctx)
		done := make(chan struct{}, 2)
		go func() {
			freshGrades, gradesErr = a.jwxtAPI.FetchGrades(ctx, term)
			if gradesErr == nil {
				_ = a.store.ReplaceGrades(ctx, term.XNM, term.XQM, freshGrades)
			}
			done <- struct{}{}
		}()
		go func() {
			freshExams, examsErr = a.jwxtAPI.FetchExams(ctx, term)
			if examsErr == nil {
				_ = a.store.ReplaceExams(ctx, term.XNM, term.XQM, freshExams)
			}
			done <- struct{}{}
		}()
		<-done
		<-done

		if gradesErr == nil || examsErr == nil {
			a.markHistTermLoaded(termKey)
		}

		a.runUI(func() {
			if a.state.SelectedTerm.Peek() != term {
				return
			}
			a.state.TermLoading.Set(false)
			if gradesErr == nil {
				a.state.Grades.Set(freshGrades)
			}
			if examsErr == nil {
				a.state.Exams.Set(freshExams)
			}
			if gradesErr != nil && len(cachedGrades) == 0 {
				a.toast("成绩查询失败：" + FriendlyError(gradesErr))
			}
		})
	}()
}

func (a *App) loadGradeDetailAsync(grade domain.Grade) {
	a.state.SelectedGrade.Set(&grade)
	a.state.GradeDetailLoading.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
		defer cancel()
		items, err := a.jwxtAPI.FetchGradeDetail(ctx, grade)
		a.runUI(func() {
			a.state.GradeDetailLoading.Set(false)
			if err != nil {
				a.toast(FriendlyError(err))
				return
			}
			a.state.GradeDetails.Set(items)
		})
	}()
}

// ---------------------------------------------------------------- Tools (Cache-First)

func (a *App) ensureToolsTabLoaded(tab int) {
	if !a.state.LoggedIn.Peek() {
		return
	}
	if strings.TrimSpace(a.state.AuthBrokenReason.Peek()) != "" {
		return
	}
	switch tab {
	case 0: // Academic: 24h TTL or nil
		if a.state.AcademicLoading.Peek() {
			return
		}
		ov := a.state.AcademicOverview.Peek()
		fetchedAt := a.state.Settings.Peek().AcademicFetchedAt
		if fetchedAt <= 0 && ov != nil {
			fetchedAt = ov.FetchedAt
		}
		if ov == nil || fetchedAt <= 0 || time.Since(time.UnixMilli(fetchedAt)) >= academicCacheTTL {
			a.refreshAcademicAsync()
		}
	case 1: // Cert: once per session
		if !a.state.CertLoading.Peek() && !a.isCertLoaded() {
			a.refreshCertAsync()
		}
	case 2: // Textbooks: DB cache first, network only when empty and unloaded
		if a.state.TextbookLoading.Peek() {
			return
		}
		term := a.state.SelectedTerm.Peek()
		if term.XNM == "" || term.XQM == "" {
			term = jwxt.CurrentTerm(time.Now())
		}
		key := jwxt.TermKey(term)
		go func() {
			ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
			cached, _ := a.store.ListTextbooks(ctx, term.XNM, term.XQM)
			cancel()
			if len(cached) > 0 {
				a.runUI(func() { a.state.Textbooks.Set(cached) })
				return
			}
			if !a.isTextbookTermLoaded(key) {
				a.refreshTextbooksAsync(term)
			}
		}()
	case 3: // Inbox: already hydrated from SQLite on boot; no surprise network hit.
		return
	case 4: // Eval: once per session
		if !a.state.EvalLoading.Peek() && !a.isEvalLoaded() {
			a.refreshEvalAsync()
		}
	}
}

func (a *App) refreshAcademicAsync() {
	a.runUI(func() {
		a.state.AcademicLoading.Set(true)
		a.state.AcademicError.Set("")
		go func() {
			ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
			defer cancel()
			snap, err := a.jwxtAPI.FetchAcademic(ctx)
			if err != nil {
				msg := FriendlyError(err)
				a.runUI(func() {
					a.state.AcademicLoading.Set(false)
					a.state.AcademicError.Set(msg)
				})
				return
			}
			nowMs := time.Now().UnixMilli()
			if snap.Overview.FetchedAt <= 0 {
				snap.Overview.FetchedAt = nowMs
			}
			_ = a.store.SaveAcademic(ctx, snap.Overview, snap.Nodes, snap.Courses, snap.TreeError == "")
			ov := snap.Overview
			a.runUI(func() {
				a.state.AcademicLoading.Set(false)
				a.state.AcademicOverview.Set(&ov)
				a.state.CurriculumNodes.Set(snap.Nodes)
				a.state.CurriculumCourses.Set(snap.Courses)
				a.updateSettings(func(cfg *domain.Settings) {
					cfg.AcademicFetchedAt = ov.FetchedAt
				})
			})
		}()
	})
}

func (a *App) refreshCertAsync() {
	a.runUI(func() {
		a.state.CertLoading.Set(true)
		a.state.CertError.Set("")
		go func() {
			ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
			defer cancel()
			types, errT := a.certAPI.FetchCertTypes(ctx)
			records, errR := a.certAPI.FetchRecords(ctx)
			transcripts, _ := a.certAPI.FetchPrintDocs(ctx, cert.KindTranscript)
			proves, _ := a.certAPI.FetchPrintDocs(ctx, cert.KindProve)
			docs := append(transcripts, proves...)
			if errT == nil || errR == nil || len(docs) > 0 {
				a.markCertLoaded()
			}
			a.runUI(func() {
				a.state.CertLoading.Set(false)
				if errT != nil && errR != nil && len(docs) == 0 {
					a.state.CertError.Set(FriendlyError(errT))
					return
				}
				a.state.CertTypes.Set(types)
				a.state.CertRecords.Set(records)
				a.state.PrintDocs.Set(docs)
			})
		}()
	})
}

func (a *App) previewCertAsync(docNo string) {
	a.state.CertLoading.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
		defer cancel()
		data, err := a.certAPI.FetchCertImage(ctx, docNo)
		a.runUI(func() {
			a.state.CertLoading.Set(false)
			if err != nil {
				a.toast(FriendlyError(err))
				return
			}
			a.state.CertPreviewBytes.Set(data)
			a.state.CertPreviewTitle.Set("电子证明预览")
			a.openCertPreviewInspector("电子证明预览", data)
		})
	}()
}

func (a *App) previewPrintDocAsync(doc domain.PrintDoc) {
	a.state.CertLoading.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
		defer cancel()
		data, err := a.certAPI.FetchDocPreview(ctx, doc)
		a.runUI(func() {
			a.state.CertLoading.Set(false)
			if err != nil {
				a.toast(FriendlyError(err))
				return
			}
			a.state.CertPreviewBytes.Set(data)
			a.state.CertPreviewTitle.Set(doc.Title)
			a.openCertPreviewInspector(doc.Title, data)
		})
	}()
}

func (a *App) openCertPreviewInspector(title string, imgBytes []byte) {
	src, err := ui.DecodeImage(imgBytes)
	if err != nil {
		a.toast("预览图解码失败")
		return
	}
	a.openInspector(title, func() {
		ui.Image(func() ui.ImageSource { return src })
	})
}

func (a *App) downloadCertAsync(record domain.CertRecord) {
	go func() {
		dest, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.mainWin,
			Title:       "下载电子证明",
			DefaultPath: filepath.Join(a.paths.Downloads, record.Title+".pdf"),
			Filters:     []mygo.FileFilter{{Name: "PDF", Extensions: []string{"pdf"}}},
		})
		if err != nil || dest == "" {
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
		defer cancel()
		doc, err := a.certAPI.DownloadCert(ctx, record, nil)
		if err != nil {
			a.runUI(func() { a.toast(FriendlyError(err)) })
			return
		}
		if err := os.WriteFile(dest, doc.Bytes, 0o644); err != nil {
			a.runUI(func() { a.toast("保存证明失败") })
			return
		}
		a.runUI(func() { a.toast("已保存 " + doc.FileName) })
	}()
}

func (a *App) refreshTextbooksAsync(term domain.Term) {
	if term.XNM == "" {
		term = jwxt.CurrentTerm(time.Now())
	}
	a.runUI(func() {
		a.state.TextbookLoading.Set(true)
		go func() {
			ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
			defer cancel()
			books, err := a.jwxtAPI.FetchTextbooks(ctx, term)
			if err == nil {
				_ = a.store.ReplaceTextbooks(ctx, term.XNM, term.XQM, books)
				a.markTextbookTermLoaded(jwxt.TermKey(term))
			}
			a.runUI(func() {
				a.state.TextbookLoading.Set(false)
				if err != nil {
					a.toast(FriendlyError(err))
					return
				}
				a.state.Textbooks.Set(books)
			})
		}()
	})
}

func (a *App) refreshInboxAsync() {
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
		defer cancel()
		batch, err := a.jwxtAPI.FetchMessages(ctx)
		if err == nil {
			_ = a.store.UpsertMessages(ctx, batch.Unread, batch.Read, batch.ReadOK)
		}
		filtered, filteredErr := a.jwxtAPI.FetchFilteredCourses(ctx)
		if filteredErr == nil {
			// Always replace even when len(filtered) == 0 so stale rows are cleared.
			_ = a.store.ReplaceFilteredCourses(ctx, filtered)
		}
		msgs, _ := a.store.ListMessages(ctx)
		fcs, _ := a.store.ListFilteredCourses(ctx)
		a.runUI(func() {
			if err != nil {
				a.toast(FriendlyError(err))
			}
			a.state.Messages.Set(msgs)
			a.state.FilteredCourses.Set(fcs)
			a.updateUnreadCount(msgs, fcs)
		})
	}()
}

func (a *App) markMessageSeenAsync(id string) {
	nowMs := time.Now().UnixMilli()
	prev := a.state.Messages.Peek()
	next := make([]domain.JwxtMessage, len(prev))
	copy(next, prev)
	for i := range next {
		if next[i].ID == id {
			next[i].SeenAt = nowMs
			next[i].Read = true
		}
	}
	a.state.Messages.Set(next)
	a.updateUnreadCount(next, a.state.FilteredCourses.Peek())

	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
		defer cancel()
		if err := a.store.MarkMessageSeen(ctx, id, nowMs); err != nil {
			a.runUI(func() {
				a.state.Messages.Set(prev)
				a.updateUnreadCount(prev, a.state.FilteredCourses.Peek())
				a.toast("标记已读失败")
			})
		}
	}()
}

func (a *App) markFilteredSeenAsync(id string) {
	nowMs := time.Now().UnixMilli()
	prev := a.state.FilteredCourses.Peek()
	next := make([]domain.FilteredCourse, len(prev))
	copy(next, prev)
	for i := range next {
		if next[i].ID == id {
			next[i].SeenAt = nowMs
		}
	}
	a.state.FilteredCourses.Set(next)
	a.updateUnreadCount(a.state.Messages.Peek(), next)

	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
		defer cancel()
		if err := a.store.MarkFilteredSeen(ctx, id, nowMs); err != nil {
			a.runUI(func() {
				a.state.FilteredCourses.Set(prev)
				a.updateUnreadCount(a.state.Messages.Peek(), prev)
			})
		}
	}()
}

// ---------------------------------------------------------------- Evaluation

func (a *App) refreshEvalAsync() {
	a.runUI(func() {
		a.state.EvalLoading.Set(true)
		a.state.EvalError.Set("")
		go func() {
			ctx, cancel := context.WithTimeout(a.ctx, 45*time.Second)
			defer cancel()
			courses, err := a.jwxtAPI.FetchEvalCourses(ctx)
			if err != nil {
				msg := FriendlyError(err)
				a.runUI(func() {
					a.state.EvalLoading.Set(false)
					a.state.EvalError.Set(msg)
				})
				return
			}
			a.markEvalLoaded()
			stats, _ := a.jwxtAPI.FetchEvalStats(ctx)
			var stVal domain.EvalStats
			if stats != nil {
				stVal = *stats
			} else {
				for _, c := range courses {
					switch {
					case c.Submitted():
						stVal.Submitted++
					case c.Tjzt == "0":
						stVal.Saved++
					default:
						stVal.Pending++
					}
				}
			}
			a.runUI(func() {
				a.state.EvalLoading.Set(false)
				a.state.EvalCourses.Set(courses)
				a.state.EvalStats.Set(stVal)
			})
		}()
	})
}

func (a *App) openEvalFormAsync(course domain.EvalCourse) {
	a.state.EvalLoading.Set(true)
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
		defer cancel()
		form, err := a.jwxtAPI.FetchEvalForm(ctx, course)
		a.runUI(func() {
			a.state.EvalLoading.Set(false)
			if err != nil {
				a.toast(FriendlyError(err))
				return
			}
			a.state.SelectedEvalCourse.Set(&course)
			a.state.EvalForm.Set(form)
		})
	}()
}

func (a *App) saveEvalFormAsync(course domain.EvalCourse, form domain.EvalForm) {
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
		defer cancel()
		ok, msg, err := a.jwxtAPI.SaveEvalForm(ctx, course, form)
		a.runUI(func() {
			if err != nil {
				a.toast(FriendlyError(err))
				return
			}
			if ok {
				a.toast("已保存评教草稿")
				a.refreshEvalAsync()
			} else {
				a.toast(msg)
			}
		})
	}()
}

func (a *App) submitEvalFormAsync(course domain.EvalCourse, form domain.EvalForm) {
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
		defer cancel()
		ok, msg, err := a.jwxtAPI.SubmitEvalForm(ctx, course, form)
		a.runUI(func() {
			if err != nil {
				a.toast(FriendlyError(err))
				return
			}
			if ok {
				a.toast("评教已提交")
				a.state.SelectedEvalCourse.Set(nil)
				a.state.EvalForm.Set(nil)
				a.refreshEvalAsync()
			} else {
				a.toast(msg)
			}
		})
	}()
}

// ---------------------------------------------------------------- Plugins & MCP

func (a *App) togglePluginAsync(id string, enabled bool) {
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
		defer cancel()
		err := a.plugins.SetEnabled(ctx, id, enabled)
		a.refreshPluginSnapshot(ctx, id)
		if err != nil {
			a.runUI(func() { a.toast(FriendlyError(err)) })
		}
	}()
}

func (a *App) configurePluginAsync(id string, patch map[string]any) {
	go func() {
		p, ok := a.plugins.Get(id)
		if !ok {
			return
		}
		if err := p.Configure(patch); err != nil {
			a.runUI(func() { a.toast(FriendlyError(err)) })
			return
		}
		ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
		defer cancel()
		a.refreshPluginSnapshot(ctx, id)
	}()
}

func (a *App) refreshPluginAsync(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
		defer cancel()
		if a.plugins.IsEnabled(ctx, id) {
			_ = a.plugins.Start(ctx, id)
		}
		a.refreshPluginSnapshot(ctx, id)
	}()
}

func (a *App) refreshPluginSnapshot(ctx context.Context, id string) {
	p, ok := a.plugins.Get(id)
	if !ok {
		return
	}
	enabled := a.plugins.IsEnabled(ctx, id)
	st := p.Status()
	tools := p.Tools()
	cfg := p.Config()
	audits, _ := a.store.ListAudit(ctx, id, 50)
	bound := a.vault.MoodleWsToken() != ""
	a.runUI(func() {
		a.state.PluginEnabled.Set(enabled)
		a.state.PluginStatus.Set(st)
		a.state.PluginTools.Set(tools)
		a.state.PluginConfig.Set(cfg)
		a.state.PluginAudits.Set(audits)
		a.state.MoodleTokenBound.Set(bound)
	})
}

func (a *App) saveMoodleTokenAsync(raw string) {
	if !a.session.SaveMoodleTokenManually(raw) {
		a.toast("请输入有效的 32 位十六进制手机端密钥")
		return
	}
	a.stopLanPairing()
	a.state.MoodleTokenBound.Set(true)
	a.toast("已绑定手机端密钥，正在同步砺儒云")
	a.refreshPluginAsync(moodlemcp.PluginID)
	a.syncMoodleAsync()
}

func (a *App) clearPluginAuditAsync(id string) {
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
		defer cancel()
		if err := a.store.ClearAudit(ctx, id); err != nil {
			a.runUI(func() { a.toast("清空失败") })
			return
		}
		a.runUI(func() {
			a.state.PluginAudits.Set(nil)
			a.toast("已清空审计日志")
		})
	}()
}

// ---------------------------------------------------------------- Agent Config & Doubao

func (a *App) detectAgentsAsync() {
	go func() {
		list := a.agentMgr.DetectAll()
		a.runUI(func() { a.state.AgentStatuses.Set(list) })
	}()
}

func (a *App) importAgentAsync(id string, force bool) {
	go func() {
		res, err := a.agentMgr.Import(agentcfg.AgentID(id), force)
		list := a.agentMgr.DetectAll()
		a.runUI(func() {
			a.state.AgentStatuses.Set(list)
			if err != nil {
				a.toast(FriendlyError(err))
				return
			}
			msg := res.Message
			if msg == "" {
				msg = "已导入 MCP 配置"
			}
			a.toast(msg)
		})
	}()
}

func (a *App) removeAgentAsync(id string) {
	go func() {
		res, err := a.agentMgr.Remove(agentcfg.AgentID(id), true)
		list := a.agentMgr.DetectAll()
		a.runUI(func() {
			a.state.AgentStatuses.Set(list)
			if err != nil {
				a.toast(FriendlyError(err))
				return
			}
			if !res.Changed {
				a.toast("未找到可移除的配置")
				return
			}
			snap := res.Snapshot
			a.toastAction("已移除 "+id+" 配置", "撤销", func() {
				go func() {
					if uerr := a.agentMgr.Undo(snap); uerr != nil {
						a.runUI(func() { a.toast("撤销失败") })
						return
					}
					next := a.agentMgr.DetectAll()
					a.runUI(func() {
						a.state.AgentStatuses.Set(next)
						a.toast("已恢复配置")
					})
				}()
			})
		})
	}()
}

func (a *App) copyGenericJSON() {
	exe := a.state.MCPExePath.Peek()
	snippet := agentcfg.GenericJSONSnippet(exe)
	a.copyText(snippet, "已复制 JSON 配置")
}

func (a *App) copyGenericTOML() {
	exe := a.state.MCPExePath.Peek()
	snippet := agentcfg.GenericTOMLSnippet(exe)
	a.copyText(snippet, "已复制 TOML 配置")
}

func (a *App) exportDoubaoPackAsync() {
	if a.state.DoubaoExporting.Peek() {
		return
	}
	a.state.DoubaoExporting.Set(true)
	exe := a.state.MCPExePath.Peek()
	destDir := a.paths.Downloads

	go func() {
		defer a.runUI(func() { a.state.DoubaoExporting.Set(false) })
		folderPath, zipPath, err := agentcfg.ExportDoubaoSkillPack(destDir, exe)
		if err != nil {
			a.runUI(func() { a.toast("导出技能包失败：" + FriendlyError(err)) })
			return
		}
		a.toastAction("已生成豆包技能包（文件夹与 ZIP）："+folderPath, "打开目录", func() {
			mygo.Shell.ShowItemInFolder(zipPath)
		})
	}()
}

func (a *App) copyDoubaoPrompt() {
	exe := a.state.MCPExePath.Peek()
	a.copyText(agentcfg.DoubaoSetupPrompt(exe), "已复制豆包工作配置口令")
}

func (a *App) copyText(text, toastMsg string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	mygo.Clipboard.WriteText(text)
	if toastMsg != "" {
		a.toast(toastMsg)
	}
}

// ---------------------------------------------------------------- Settings & Helpers

func (a *App) updateSettings(fn func(*domain.Settings)) {
	cur := a.state.Settings.Peek()
	next := cur
	fn(&next)
	a.state.Settings.Set(next)

	if next.Theme != cur.Theme {
		a.applyNativeTheme(next.Theme)
	}
	if next.SyncIntervalMin != cur.SyncIntervalMin {
		a.syncEngine.UpdateInterval(next.SyncIntervalMin)
	}
	if next.OpenAtLogin != cur.OpenAtLogin {
		if err := platform.SetOpenAtLogin(next.OpenAtLogin); err != nil {
			a.log.Warn("set open at login failed", "err", err)
		}
	}

	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
		defer cancel()
		_ = a.store.SaveSettings(ctx, next)
	}()
}

func (a *App) updateUnreadCount(msgs []domain.JwxtMessage, fcs []domain.FilteredCourse) {
	n := 0
	for _, m := range msgs {
		if !m.Read && m.SeenAt == 0 {
			n++
		}
	}
	for _, fc := range fcs {
		if fc.SeenAt == 0 {
			n++
		}
	}
	a.state.UnreadCount.Set(n)
}

func (a *App) termStartDate(term domain.Term) time.Time {
	start, _ := jwxt.ResolveTermStart(term, a.state.Settings.Peek().TermStartDates)
	return start
}

func (a *App) todayWeek() int {
	return a.todayWeekAt(time.Now())
}

func (a *App) todayWeekAt(now time.Time) int {
	curTerm := jwxt.CurrentTerm(now)
	start := a.termStartDate(curTerm)
	w := jwxt.WeekOf(start, now)
	if w < 1 {
		return 1
	}
	return w
}
