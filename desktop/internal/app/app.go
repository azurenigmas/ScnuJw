package app

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/agentcfg"
	"github.com/azurenigmas/scnujw/desktop/internal/core/cert"
	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/core/moodle"
	"github.com/azurenigmas/scnujw/desktop/internal/core/pairing"
	"github.com/azurenigmas/scnujw/desktop/internal/core/session"
	"github.com/azurenigmas/scnujw/desktop/internal/core/store"
	coresync "github.com/azurenigmas/scnujw/desktop/internal/core/sync"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/motion"
	"github.com/azurenigmas/scnujw/desktop/internal/notify"
	"github.com/azurenigmas/scnujw/desktop/internal/platform"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin/moodlemcp"
	"github.com/azurenigmas/scnujw/desktop/internal/theme"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/icons"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/pages"
	"github.com/azurenigmas/scnujw/desktop/internal/ui/shell"
	"github.com/azurenigmas/scnujw/desktop/internal/vault"
	"github.com/azurenigmas/scnujw/desktop/internal/winnotify"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// swapNotifyBackend delegates to an atomically swappable notify.Backend so
// COM/WinRT notification initialization runs off the startup critical path.
type swapNotifyBackend struct {
	current atomic.Pointer[notify.Backend]
}

var _ notify.Backend = (*swapNotifyBackend)(nil)

func newSwapNotifyBackend(initial notify.Backend) *swapNotifyBackend {
	b := &swapNotifyBackend{}
	if initial != nil {
		b.current.Store(&initial)
	}
	return b
}

func (b *swapNotifyBackend) Set(next notify.Backend) {
	if next == nil {
		return
	}
	b.current.Store(&next)
}

func (b *swapNotifyBackend) active() notify.Backend {
	p := b.current.Load()
	if p == nil {
		return nil
	}
	return *p
}

func (b *swapNotifyBackend) Name() string {
	if cur := b.active(); cur != nil {
		return cur.Name()
	}
	return "none"
}

func (b *swapNotifyBackend) Send(ctx context.Context, msg notify.Message) error {
	if cur := b.active(); cur != nil {
		return cur.Send(ctx, msg)
	}
	return nil
}

func (b *swapNotifyBackend) Close(id string) error {
	if cur := b.active(); cur != nil {
		return cur.Close(id)
	}
	return nil
}

func (b *swapNotifyBackend) ClearAll() error {
	if cur := b.active(); cur != nil {
		return cur.ClearAll()
	}
	return nil
}

// App owns the full desktop application lifecycle, services, windows, and system tray.
type App struct {
	ctx    context.Context
	cancel context.CancelFunc

	paths         platform.Paths
	log           *slog.Logger
	vault         *vault.Vault
	store         *store.Store
	session       *session.Manager
	jwxtAPI       *jwxt.API
	moodleAPI     *moodle.API
	moodleRepo    *moodle.Repository
	certAPI       *cert.Client
	syncEngine    *coresync.Engine
	notifyBackend *swapNotifyBackend
	notifier      *notify.Engine
	host          *Host
	plugins       *plugin.Registry
	agentMgr      *agentcfg.Manager

	state            *pages.State
	inspectorOpen    *ui.Signal[bool]
	inspectorTitle   *ui.Signal[string]
	inspectorMu      sync.RWMutex
	inspectorBody    func()
	inspectorVersion *ui.Signal[int]

	mainWin *mygo.Window
	popupWin *mygo.Window
	tray    *mygo.Tray
	uiCtx   *ui.Context

	// Debounced window bounds persistence.
	boundsSaveMu    sync.Mutex
	boundsSaveTimer *time.Timer

	// Ephemeral LAN pairing server lifecycle.
	pairingMu  sync.Mutex
	pairingSrv *pairing.Server
	pairingGen uint64

	// Cache-first session guards (reset on login/logout).
	guardMu              sync.Mutex
	loadedTextbookTerms  map[string]bool
	loadedHistTerms      map[string]bool
	loadedTimetableTerms map[string]bool
	certLoaded           bool
	evalLoaded           bool

	trayNoticeShown bool
	quitting        bool
	reminderStop    chan struct{}
}

// storeEventAdapter adapts store.Store to notify.EventStore.
type storeEventAdapter struct {
	store *store.Store
}

func (a storeEventAdapter) IsEventNotified(ctx context.Context, key string) (bool, error) {
	return a.store.IsEventNotified(ctx, key)
}

func (a storeEventAdapter) RecordEventNotified(ctx context.Context, key, kind, _, _ string) error {
	return a.store.RecordEventNotified(ctx, key, kind, time.Now().UnixMilli())
}

// Run boots the ScnuJw desktop GUI application (acquiring the single-instance lock).
func Run() error {
	mygo.App.SetName("ScnuJw")
	if !platform.RequestSingleInstanceLock() {
		return nil
	}

	paths, err := platform.ResolveAndEnsure()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	stState := pages.NewState()
	a := &App{
		ctx:                 ctx,
		cancel:              cancel,
		paths:               paths,
		log:                 slog.New(moodlemcp.WrapRedactedHandler(slog.NewTextHandler(io.Discard, nil))),
		state:               stState,
		inspectorOpen:       stState.InspectorOpen,
		inspectorTitle:      ui.NewSignal(""),
		inspectorVersion:    ui.NewSignal(0),
		loadedTextbookTerms:  make(map[string]bool),
		loadedHistTerms:      make(map[string]bool),
		loadedTimetableTerms: make(map[string]bool),
		reminderStop:         make(chan struct{}),
	}

	v, err := vault.Open(paths.UserData)
	if err != nil {
		a.close()
		return fmt.Errorf("open vault: %w", err)
	}
	a.vault = v

	st, err := store.Open(ctx, paths.DBPath())
	if err != nil {
		a.close()
		return fmt.Errorf("open store: %w", err)
	}
	a.store = st

	a.session = session.NewManager(v)
	a.jwxtAPI = jwxt.NewAPI(a.session)
	a.moodleAPI = moodle.NewAPI(a.session)
	a.moodleRepo = moodle.NewRepository(a.moodleAPI, st, a.session)
	a.certAPI = cert.NewClient(a.session)
	a.syncEngine = coresync.NewEngine(a.jwxtAPI, a.moodleRepo, st, a.session)

	exePath, _ := os.Executable()
	exePath = agentcfg.NormalizeExePath(exePath)
	a.state.MCPExePath.Set(exePath)
	a.agentMgr = agentcfg.NewManager(agentcfg.Options{
		LocalAppDataDir: os.Getenv("LOCALAPPDATA"),
		BackupDir:       paths.AgentBackupDir(""),
		ExePath:         exePath,
	})

	// Notification backend starts immediately with MyGo fallback; WinRT native
	// toast backend initializes asynchronously after createMainWindow().
	mygoBackend := notify.NewMyGoBackend()
	a.notifyBackend = newSwapNotifyBackend(mygoBackend)
	a.notifier = notify.NewEngine(a.notifyBackend, storeEventAdapter{store: st}, a.log)

	// Host & builtin plugin registry.
	a.host = NewHost(HostOptions{
		Vault:  v,
		KV:     st,
		Paths:  paths,
		Logger: a.log,
		OnNotify: func(req plugin.NotifyRequest) {
			prio := notify.PriorityNormal
			if req.Silent {
				prio = notify.PrioritySilent
			}
			_ = a.notifyBackend.Send(a.ctx, notify.Message{
				ID:       req.ID,
				Group:    "plugin",
				Kind:     notify.KindPlugin,
				Priority: prio,
				Title:    req.Title,
				Body:     req.Body,
				DeepLink: req.DeepLink,
			})
		},
		OnToast: a.toast,
		OnEmit: func(ev plugin.Event) {
			if ev.PluginID != moodlemcp.PluginID {
				return
			}
			switch ev.Kind {
			case "status":
				if ps, ok := ev.Payload.(plugin.Status); ok {
					a.runUI(func() { a.state.PluginStatus.Set(ps) })
				}
			case "audit":
				go func() {
					audits, _ := a.store.ListAudit(a.ctx, moodlemcp.PluginID, 50)
					a.runUI(func() { a.state.PluginAudits.Set(audits) })
				}()
			}
		},
	})
	a.plugins = plugin.NewRegistry(a.host)
	_ = a.plugins.Register(moodlemcp.New())

	// Wire UI actions.
	a.state.Actions = a.buildActions()

	// Load initial settings before window opens.
	if cfg, err := st.LoadSettings(ctx); err == nil {
		a.state.Settings.Set(cfg)
		a.state.ToolsTab.Set(cfg.ToolsTab)
		if cfg.LastSyncAt > 0 {
			a.state.LastSyncText.Set(time.UnixMilli(cfg.LastSyncAt).Format("15:04"))
		}
		if reason := strings.TrimSpace(cfg.AuthBrokenReason); reason != "" {
			a.state.AuthBrokenReason.Set(reason)
			a.syncEngine.SetAuthHalted(true)
		}
	}

	// Precompute initial term & real today week so first frame shows accurate week metadata.
	now := time.Now()
	curTerm := jwxt.CurrentTerm(now)
	initWeek := a.todayWeekAt(now)
	a.state.TimetableTerm.Set(curTerm)
	a.state.TodayWeek.Set(initWeek)
	a.state.CurrentWeek.Set(initWeek)

	if v.HasCredentials() || a.session.HasJwxtSession() {
		a.state.LoggedIn.Set(true)
		a.state.StudentID.Set(v.StudentID())
		a.state.StudentName.Set(v.StudentName())
		a.state.Route.Set(domain.RouteTimetable)
	}
	a.state.MoodleTokenBound.Set(v.MoodleWsToken() != "")

	// Handle second-instance focus & deep link args.
	platform.OnSecondInstance(func(args []string, _ string) {
		a.showMainWindow()
		for _, arg := range args {
			if strings.HasPrefix(strings.ToLower(arg), notify.DeepLinkScheme+"://") {
				a.handleDeepLink(arg)
			}
		}
	})
	mygo.App.OnOpenURL(func(rawURL string) {
		a.handleDeepLink(rawURL)
	})

	mygo.App.OnBeforeQuit(func(_ *mygo.QuitEvent) {
		a.quitting = true
		a.persistCurrentWindowBounds()
		a.close()
	})

	mygo.App.OnReady(func() {
		a.createMainWindow()

		// Warm up frequently used icons and WinRT notifications off the UI thread.
		go icons.WarmupCommon()
		go a.initWinNotifyAsync(mygoBackend)

		if err := a.setupTray(); err != nil {
			a.log.Warn("tray init failed", "err", err)
		}
		a.startBackgroundServices()

		// Handle initial deep link passed on cold start.
		for _, arg := range os.Args[1:] {
			if strings.HasPrefix(strings.ToLower(arg), notify.DeepLinkScheme+"://") {
				a.handleDeepLink(arg)
			}
		}
	})

	return mygo.App.Run()
}

func (a *App) initWinNotifyAsync(fallback notify.Backend) {
	native, err := winnotify.New(winnotify.Options{})
	if err != nil {
		a.log.Warn("winnotify unavailable, using mygo backend", "err", err)
		return
	}
	a.notifyBackend.Set(notify.NewFallbackBackend(native, fallback, a.log))
}

func themeSourceFor(mode domain.ThemeMode) mygo.ThemeSource {
	switch mode {
	case domain.ThemeLight:
		return mygo.ThemeLight
	case domain.ThemeDark:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

func (a *App) applyNativeTheme(mode domain.ThemeMode) {
	src := themeSourceFor(mode)
	mygo.Theme.SetSource(src)
	if a.mainWin != nil {
		a.mainWin.SetWindowButtonsTheme(src)
	}
}

func (a *App) createMainWindow() {
	startHidden := platform.WasOpenedAtLogin()
	initCfg := a.state.Settings.Peek()
	initBounds, initWA := a.initialMainWindowBounds(initCfg)
	mygo.Theme.SetSource(themeSourceFor(initCfg.Theme))

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:          "ScnuJw",
		Width:          initBounds.Width,
		Height:         initBounds.Height,
		Position:       &mygo.Point{X: initBounds.X, Y: initBounds.Y},
		MinWidth:       minWinW,
		MinHeight:      effectiveMinHeight(initWA),
		Hidden:         startHidden,
		TitleBarStyle:  mygo.TitleBarHidden,
		TitleBarHeight: int(theme.TopBarHeight),
		Content: ui.View(func() {
			a.uiCtx = ui.Current()
			theme.WatchTheme(func() domain.ThemeMode {
				return a.state.Settings.Get().Theme
			})
			ui.Effect(func() {
				a.applyNativeTheme(a.state.Settings.Get().Theme)
			})
			ui.Effect(func() {
				motion.ApplyMotion(a.uiCtx, a.state.Settings.Get().Motion)
			})

			winSz := a.uiCtx.Size()
			if w := winSz.Peek().Width; w > 0 {
				a.state.WindowWidth.Set(w)
			}
			ui.Watch(winSz.Get, func(sz, _ ui.Size) {
				if sz.Width > 0 && a.state.WindowWidth.Peek() != sz.Width {
					a.state.WindowWidth.Set(sz.Width)
				}
			})

			ui.Dynamic(func() {
				if !a.state.LoggedIn.Get() || a.state.Route.Get() == domain.RouteLogin {
					pages.LoginPage(a.state)
					return
				}
				shell.AppShell(shell.Config{
					ActiveRoute:     a.state.Route,
					CompactVertical: a.state.CompactVertical,
					HubSubPage:      a.state.HubSubPage,
					Syncing:         a.state.Syncing.Get,
					MoodleBadge: func() int {
						n := 0
						now := time.Now().UnixMilli()
						for _, as := range a.state.Assignments.Get() {
							if !as.Submitted && as.DueDate > now {
								n++
							}
						}
						return n
					},
					InboxBadge:         a.state.UnreadCount.Get,
					OnSync:             a.syncAllAsync,
					OnToggleWindowMode: a.toggleWindowMode,
					VerticalHubContent: func() {
						pages.HubPage(a.state)
					},
					Content: func(r domain.Route) {
						switch r {
						case domain.RouteTimetable:
							pages.TimetablePage(a.state)
						case domain.RouteMoodle:
							pages.MoodlePage(a.state)
						case domain.RouteGrades:
							pages.GradesPage(a.state)
						case domain.RouteTools:
							pages.ToolsPage(a.state)
						case domain.RoutePlugins:
							pages.PluginsPage(a.state)
						case domain.RouteSettings:
							pages.SettingsPage(a.state)
						default:
							pages.TimetablePage(a.state)
						}
					},
					InspectorOpen:  a.state.InspectorOpen,
					InspectorTitle: a.inspectorTitle.Get,
					InspectorContent: func() {
						_ = a.inspectorVersion.Get()
						a.inspectorMu.RLock()
						body := a.inspectorBody
						a.inspectorMu.RUnlock()
						if body != nil {
							body()
						}
					},
				})
			})
		}),
	})
	if win == nil {
		a.log.Error("create main window failed")
		return
	}
	a.mainWin = win
	win.SetWindowButtonsTheme(themeSourceFor(initCfg.Theme))

	win.OnMove(func() {
		a.scheduleBoundsPersist()
	})
	win.OnResize(func() {
		a.scheduleBoundsPersist()
	})
	win.OnClose(func(e *mygo.CloseEvent) {
		a.persistCurrentWindowBounds()
		if a.quitting {
			return
		}
		if a.state.Settings.Peek().CloseToTray {
			e.PreventDefault()
			win.Hide()
			if !a.trayNoticeShown {
				a.trayNoticeShown = true
				a.toast("已最小化到托盘")
			}
		}
	})
}

// shouldStartupAutoSync implements Android's 15-minute TTL + persisted AuthBrokenReason
// circuit breaker gate for foreground cold-start sync.
func shouldStartupAutoSync(cfg domain.Settings, cachedCourseCount int, now time.Time) (syncNow bool, authHalted bool) {
	if strings.TrimSpace(cfg.AuthBrokenReason) != "" {
		return false, true
	}
	if cachedCourseCount > 0 && !coresync.IsStale(cfg.LastSyncAt, now) {
		return false, false
	}
	return true, false
}

func (a *App) startBackgroundServices() {
	interval := a.state.Settings.Peek().SyncIntervalMin
	a.syncEngine.StartScheduler(a.ctx, interval, func(outcome domain.SyncOutcome) {
		a.handleSyncOutcome(outcome, false)
	})

	// Single bootstrap goroutine: 2-stage SQLite hydrate -> plugins -> agent scan -> startup sync gate.
	go func() {
		cachedCourses := a.loadFromStore()

		a.plugins.StartEnabled(a.ctx)
		a.refreshPluginSnapshot(a.ctx, moodlemcp.PluginID)
		a.detectAgentsAsync()

		if !a.state.LoggedIn.Peek() {
			return
		}
		cfg := a.state.Settings.Peek()
		syncNow, authHalted := shouldStartupAutoSync(cfg, cachedCourses, time.Now())
		if authHalted {
			a.syncEngine.SetAuthHalted(true)
			a.runUI(func() {
				a.state.AuthBrokenReason.Set(cfg.AuthBrokenReason)
			})
			return
		}
		if syncNow {
			a.syncAllAsync()
		}
	}()

	// Minute ticker for upcoming class reminders & assignment DDL alerts.
	go a.reminderLoop()
}

func (a *App) reminderLoop() {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-a.reminderStop:
			return
		case now := <-ticker.C:
			if !a.state.LoggedIn.Peek() {
				continue
			}
			tw := a.todayWeekAt(now)
			if a.state.TodayWeek.Peek() != tw {
				a.runUI(func() { a.state.TodayWeek.Set(tw) })
			}
			cfg := a.state.Settings.Peek()
			ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
			_ = a.notifier.CheckUpcomingClasses(ctx, now, tw, a.state.Courses.Peek(), cfg)
			_ = a.notifier.CheckDeadlines(ctx, now, a.state.Assignments.Peek(), a.state.Quizzes.Peek(), cfg)
			cancel()
		}
	}
}

func filterTermsByStudentID(terms []domain.Term, studentID string) []domain.Term {
	if len(studentID) < 4 {
		return terms
	}
	enrollYear := 0
	for i := 0; i < 4; i++ {
		c := studentID[i]
		if c < '0' || c > '9' {
			return terms
		}
		enrollYear = enrollYear*10 + int(c-'0')
	}
	if enrollYear < 2000 || enrollYear > 2100 {
		return terms
	}
	filtered := make([]domain.Term, 0, len(terms))
	for _, t := range terms {
		y := 0
		for i := 0; i < len(t.XNM); i++ {
			if t.XNM[i] >= '0' && t.XNM[i] <= '9' {
				y = y*10 + int(t.XNM[i]-'0')
			}
		}
		if y >= enrollYear {
			filtered = append(filtered, t)
		}
	}
	if len(filtered) == 0 {
		return terms
	}
	return filtered
}

// loadFromStore performs a 2-stage SQLite bootstrap:
//   - Stage 1 (immediate): loads current-term Courses + TodayWeek/CurrentWeek and pushes
//     to UI right away so Timetable paints on the very first frame.
//   - Stage 2 (immediately after): loads all secondary tables and pushes in one batched UI call.
//
// Returns the number of cached courses for the current term.
func (a *App) loadFromStore() int {
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()

	now := time.Now()
	currentTerm := jwxt.CurrentTerm(now)
	terms := filterTermsByStudentID(jwxt.RecentTerms(8, now, true), a.vault.StudentID())

	selected := a.state.SelectedTerm.Peek()
	if selected.XNM == "" || selected.XQM == "" {
		cfg := a.state.Settings.Peek()
		if cfg.ActiveXNM != "" && cfg.ActiveXQM != "" {
			selected = domain.Term{XNM: cfg.ActiveXNM, XQM: cfg.ActiveXQM}
		} else {
			selected = currentTerm
		}
	}
	viewedTerm := a.state.TimetableTerm.Peek()
	if viewedTerm.XNM == "" || viewedTerm.XQM == "" {
		viewedTerm = currentTerm
	}
	tw := a.todayWeekAt(now)

	// Stage 1: Timetable courses first for instant first paint.
	courses, _ := a.store.ListCourses(ctx, currentTerm.XNM, currentTerm.XQM)
	var viewedCourses []domain.Course
	if viewedTerm != currentTerm {
		viewedCourses, _ = a.store.ListCourses(ctx, viewedTerm.XNM, viewedTerm.XQM)
	}
	a.runUI(func() {
		a.state.Terms.Set(terms)
		if cur := a.state.TimetableTerm.Peek(); cur.XNM == "" || cur.XQM == "" {
			a.state.TimetableTerm.Set(currentTerm)
		}
		a.state.SelectedTerm.Set(selected)
		a.state.TodayWeek.Set(tw)
		if a.state.TimetableTerm.Peek() == currentTerm && (a.state.CurrentWeek.Peek() <= 0 || len(a.state.Courses.Peek()) == 0) {
			a.state.CurrentWeek.Set(tw)
		}
		a.state.Courses.Set(courses)
		if viewedTerm != currentTerm && a.state.TimetableTerm.Peek() == viewedTerm {
			a.state.TimetableCourses.Set(viewedCourses)
		}
	})

	// Stage 2: Secondary datasets batched into one UI update.
	grades, _ := a.store.ListGrades(ctx, selected.XNM, selected.XQM)
	secGrades, _ := a.store.ListSecondClassGrades(ctx)
	exams, _ := a.store.ListExams(ctx, selected.XNM, selected.XQM)
	mCourses, _ := a.store.ListMoodleCourses(ctx)
	assigns, _ := a.store.ListAssignments(ctx)
	anns, _ := a.store.ListAnnouncements(ctx)
	quizzes, _ := a.store.ListQuizzes(ctx)
	files, _ := a.store.ListMoodleFiles(ctx)
	ov, nodes, currCourses, _ := a.store.LoadAcademic(ctx)
	msgs, _ := a.store.ListMessages(ctx)
	fcs, _ := a.store.ListFilteredCourses(ctx)
	books, _ := a.store.ListTextbooks(ctx, selected.XNM, selected.XQM)

	a.runUI(func() {
		a.state.Grades.Set(grades)
		a.state.SecondClassGrades.Set(secGrades)
		a.state.Exams.Set(exams)
		a.state.MoodleCourses.Set(mCourses)
		a.state.Assignments.Set(assigns)
		a.state.Announcements.Set(anns)
		a.state.Quizzes.Set(quizzes)
		a.state.MoodleFiles.Set(files)
		a.state.AcademicOverview.Set(ov)
		a.state.CurriculumNodes.Set(nodes)
		a.state.CurriculumCourses.Set(currCourses)
		a.state.Messages.Set(msgs)
		a.state.FilteredCourses.Set(fcs)
		a.state.Textbooks.Set(books)
		a.updateUnreadCount(msgs, fcs)
		if name := a.vault.StudentName(); name != "" && a.state.StudentName.Peek() != name {
			a.state.StudentName.Set(name)
		}
	})

	return len(courses)
}

func (a *App) loadFromStoreAsync() {
	go a.loadFromStore()
}

// ParseDeepLinkRoute maps a scnujw:// deep link to a destination route, tools tab, and optional entity ID.
func ParseDeepLinkRoute(rawURL string) (route domain.Route, toolsTab int, target string, id string, ok bool) {
	dl, valid := notify.ParseDeepLink(rawURL)
	if !valid {
		return "", 0, "", "", false
	}
	switch dl.Target {
	case "assign":
		return domain.RouteMoodle, 0, "assign", dl.ID, true
	case "course":
		return domain.RouteTimetable, 0, "course", dl.ID, true
	case "grades":
		return domain.RouteGrades, 0, "grades", "", true
	case "inbox":
		return domain.RouteTools, 3, "inbox", "", true
	case "login":
		return domain.RouteLogin, 0, "login", "", true
	case "plugins":
		return domain.RoutePlugins, 0, "plugins", "", true
	case "timetable":
		return domain.RouteTimetable, 0, "timetable", "", true
	default:
		return "", 0, "", "", false
	}
}

func (a *App) handleDeepLink(rawURL string) {
	route, toolsTab, target, id, ok := ParseDeepLinkRoute(rawURL)
	if !ok {
		return
	}
	a.showMainWindow()
	a.runUI(func() {
		switch target {
		case "assign":
			for _, as := range a.state.Assignments.Peek() {
				if as.ID == id {
					cp := as
					a.state.SelectedAssignment.Set(&cp)
					break
				}
			}
			a.state.MoodleTab.Set(0)
		case "course":
			for _, c := range a.state.Courses.Peek() {
				if c.ID == id {
					cp := c
					a.state.SelectedCourse.Set(&cp)
					break
				}
			}
		case "inbox":
			a.state.ToolsTab.Set(toolsTab)
		}
		a.state.Route.Set(route)
	})
}

func (a *App) showMainWindow() {
	if a.popupWin != nil && !a.popupWin.IsDestroyed() {
		a.popupWin.Hide()
	}
	if a.mainWin == nil {
		a.createMainWindow()
	}
	if a.mainWin != nil {
		a.mainWin.Show()
		a.mainWin.Restore()
		a.mainWin.Focus()
	}
}

func (a *App) openInspector(title string, body func()) {
	a.inspectorMu.Lock()
	a.inspectorBody = body
	a.inspectorMu.Unlock()
	a.inspectorTitle.Set(title)
	a.inspectorVersion.Set(a.inspectorVersion.Peek() + 1)
	a.inspectorOpen.Set(true)
}

func (a *App) closeInspector() {
	a.inspectorOpen.Set(false)
}

func (a *App) toast(msg string) {
	if msg == "" {
		return
	}
	a.runUI(func() {
		if a.uiCtx != nil {
			a.uiCtx.Toast(msg)
		}
	})
}

func (a *App) toastAction(msg, actionLabel string, fn func()) {
	a.runUI(func() {
		if a.uiCtx != nil {
			a.uiCtx.ToastAction(msg, actionLabel, fn)
		}
	})
}

func (a *App) runUI(fn func()) {
	if fn == nil {
		return
	}
	if a.mainWin != nil {
		a.mainWin.Update(fn)
		return
	}
	fn()
}

func (a *App) quitApp() {
	a.quitting = true
	a.persistCurrentWindowBounds()
	a.close()
	mygo.App.Quit()
}

func (a *App) close() {
	a.stopBoundsSaveTimer()
	a.stopLanPairingServer()
	if a.cancel != nil {
		a.cancel()
	}
	if a.reminderStop != nil {
		select {
		case <-a.reminderStop:
		default:
			close(a.reminderStop)
		}
	}
	if a.syncEngine != nil {
		a.syncEngine.StopScheduler()
	}
	if a.plugins != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = a.plugins.Close(ctx)
		cancel()
	}
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
	if a.store != nil {
		_ = a.store.Close()
		a.store = nil
	}
}
