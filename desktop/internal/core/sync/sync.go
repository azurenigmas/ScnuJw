package sync

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/core/moodle"
	"github.com/azurenigmas/scnujw/desktop/internal/core/session"
	"github.com/azurenigmas/scnujw/desktop/internal/core/store"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

const (
	ModuleTimetable = "timetable"
	ModuleGrades    = "grades"
	ModuleExams     = "exams"
	ModuleMoodle    = "moodle"
	ModuleMessages  = "messages"

	// AutoRefreshStaleTTL is the cache staleness threshold for automatic foreground refresh.
	AutoRefreshStaleTTL = 15 * time.Minute
)

// IsStale reports whether a cached sync timestamp (unix ms) is missing or older than AutoRefreshStaleTTL.
func IsStale(lastSyncAtMs int64, now time.Time) bool {
	if lastSyncAtMs <= 0 {
		return true
	}
	return now.Sub(time.UnixMilli(lastSyncAtMs)) >= AutoRefreshStaleTTL
}

// Engine coordinates concurrent JWXT + Moodle + messages/filtered sync and runs
// a hot-reconfigurable background scheduler with exponential backoff (30m -> 60m -> 120m).
type Engine struct {
	jwxt    *jwxt.API
	moodle  *moodle.Repository
	store   *store.Store
	session *session.Manager

	mu          sync.Mutex
	intervalMin int
	failStreak  int
	authHalted  bool
	running     bool
	cancel      context.CancelFunc
	updateCh    chan struct{}
	triggerCh   chan struct{}
}

// NewEngine constructs a sync Engine.
func NewEngine(jwxtAPI *jwxt.API, moodleRepo *moodle.Repository, st *store.Store, sess *session.Manager) *Engine {
	return &Engine{
		jwxt:        jwxtAPI,
		moodle:      moodleRepo,
		store:       st,
		session:     sess,
		intervalMin: 30,
		updateCh:    make(chan struct{}, 1),
		triggerCh:   make(chan struct{}, 1),
	}
}

// SyncAll performs a concurrent sync of the current academic term across all core modules.
// On first sync (no prior rows in a table), diffs are suppressed so old items do not trigger notifications.
func (e *Engine) SyncAll(ctx context.Context) domain.SyncOutcome {
	term := jwxt.CurrentTerm(time.Now())
	outcome := domain.SyncOutcome{
		Failures: make(map[string]string),
		SyncedAt: time.Now(),
	}

	var authMu sync.Mutex
	captureErr := func(err error) string {
		if err == nil {
			return ""
		}
		var se *session.SessionExpiredError
		if (errors.As(err, &se) && se.RequiresUserAction) || session.IsUserActionRequired(err.Error()) {
			authMu.Lock()
			outcome.AuthRequiresUserAction = true
			if outcome.AuthMessage == "" {
				outcome.AuthMessage = err.Error()
			}
			authMu.Unlock()
		}
		return err.Error()
	}

	// Prewarm JWXT session once so concurrent requests do not race the relogin lock.
	prewarmErr := e.session.EnsureJwxtSessionAlive(ctx)
	var jwxtFatal bool
	if prewarmErr != nil {
		var se *session.SessionExpiredError
		if (errors.As(prewarmErr, &se) && se.RequiresUserAction) || session.IsUserActionRequired(prewarmErr.Error()) {
			jwxtFatal = true
			outcome.AuthRequiresUserAction = true
			outcome.AuthMessage = prewarmErr.Error()
		}
	}

	var (
		wg            sync.WaitGroup
		mu            sync.Mutex
		mergedDiff    domain.SyncDiff
		timetableErr  error
		gradesErr     error
		examsErr      error
		moodleErr     error
		messagesErr   error
	)

	wg.Add(7)

	// 1. Timetable
	go func() {
		defer wg.Done()
		if jwxtFatal {
			timetableErr = prewarmErr
			return
		}
		courses, err := e.jwxt.FetchTimetable(ctx, term.XNM, term.XQM)
		if err != nil {
			timetableErr = err
			return
		}
		if e.store != nil {
			if err := replaceCoursesGuarded(ctx, e.store, term.XNM, term.XQM, courses); err != nil {
				timetableErr = err
			}
		}
	}()

	// 2. Grades
	go func() {
		defer wg.Done()
		if jwxtFatal {
			gradesErr = prewarmErr
			return
		}
		grades, err := e.jwxt.FetchGrades(ctx, term)
		if err != nil {
			gradesErr = err
			return
		}
		var prev map[string]string
		if e.store != nil {
			prev, _ = e.store.GradeScoreMap(ctx, term.XNM, term.XQM)
			if err := e.store.ReplaceGrades(ctx, term.XNM, term.XQM, grades); err != nil {
				gradesErr = err
				return
			}
		}
		newGrades := diffNewGrades(prev, grades)
		if len(newGrades) > 0 {
			mu.Lock()
			mergedDiff.NewGrades = append(mergedDiff.NewGrades, newGrades...)
			mu.Unlock()
		}
	}()

	// 3. Second-class grades (best effort)
	go func() {
		defer wg.Done()
		if jwxtFatal {
			return
		}
		items, err := e.jwxt.FetchSecondClassGrades(ctx)
		if err == nil && e.store != nil {
			_ = e.store.ReplaceSecondClassGrades(ctx, items)
		}
	}()

	// 4. Exams
	go func() {
		defer wg.Done()
		if jwxtFatal {
			examsErr = prewarmErr
			return
		}
		exams, err := e.jwxt.FetchExams(ctx, term)
		if err != nil {
			examsErr = err
			return
		}
		var prev map[string]struct{}
		if e.store != nil {
			ids, _ := e.store.ExamIDs(ctx, term.XNM, term.XQM)
			prev = toSet(ids)
			if err := e.store.ReplaceExams(ctx, term.XNM, term.XQM, exams); err != nil {
				examsErr = err
				return
			}
		}
		newExams := diffNewExams(prev, exams)
		if len(newExams) > 0 {
			mu.Lock()
			mergedDiff.NewExams = append(mergedDiff.NewExams, newExams...)
			mu.Unlock()
		}
	}()

	// 5. Moodle
	go func() {
		defer wg.Done()
		if e.moodle == nil {
			return
		}
		mdiff, err := e.moodle.Refresh(ctx)
		if err != nil {
			moodleErr = err
			return
		}
		mu.Lock()
		mergedDiff = mergedDiff.Merge(mdiff)
		mu.Unlock()
	}()

	// 6. JWXT Messages
	go func() {
		defer wg.Done()
		if jwxtFatal {
			messagesErr = prewarmErr
			return
		}
		batch, err := e.jwxt.FetchMessages(ctx)
		if err != nil {
			messagesErr = err
			return
		}
		var prev map[string]struct{}
		if e.store != nil {
			ids, _ := e.store.MessageIDs(ctx)
			prev = toSet(ids)
			if err := e.store.UpsertMessages(ctx, batch.Unread, batch.Read, batch.ReadOK); err != nil {
				messagesErr = err
				return
			}
		}
		newMsgs := diffNewMessages(prev, batch.Unread)
		if len(newMsgs) > 0 {
			mu.Lock()
			mergedDiff.NewMessages = append(mergedDiff.NewMessages, newMsgs...)
			mu.Unlock()
		}
	}()

	// 7. Filtered courses (best effort)
	go func() {
		defer wg.Done()
		if jwxtFatal {
			return
		}
		items, err := e.jwxt.FetchFilteredCourses(ctx)
		if err == nil && e.store != nil {
			_ = e.store.ReplaceFilteredCourses(ctx, items)
		}
	}()

	wg.Wait()

	if timetableErr != nil {
		outcome.Failures[ModuleTimetable] = captureErr(timetableErr)
	}
	if gradesErr != nil {
		outcome.Failures[ModuleGrades] = captureErr(gradesErr)
	}
	if examsErr != nil {
		outcome.Failures[ModuleExams] = captureErr(examsErr)
	}
	if moodleErr != nil {
		outcome.Failures[ModuleMoodle] = captureErr(moodleErr)
	}
	if messagesErr != nil {
		outcome.Failures[ModuleMessages] = captureErr(messagesErr)
	}
	outcome.Diff = mergedDiff
	outcome.AcademicStale = len(mergedDiff.NewGrades) > 0

	e.recordOutcome(outcome)
	return outcome
}

// ---------------------------------------------------------------- Scheduler

// StartScheduler starts the background polling loop (idempotent).
// intervalMin: 0 = manual only, otherwise clamped to supported intervals (15/30/60).
func (e *Engine) StartScheduler(parent context.Context, intervalMin int, onResult func(domain.SyncOutcome)) {
	e.mu.Lock()
	if e.running {
		e.intervalMin = NormalizeInterval(intervalMin)
		e.mu.Unlock()
		e.signalUpdate()
		return
	}
	ctx, cancel := context.WithCancel(parent)
	e.intervalMin = NormalizeInterval(intervalMin)
	e.running = true
	e.cancel = cancel
	e.mu.Unlock()

	go e.loop(ctx, onResult)
}

// StopScheduler stops the background scheduler if running.
func (e *Engine) StopScheduler() {
	e.mu.Lock()
	cancel := e.cancel
	e.cancel = nil
	e.running = false
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// UpdateInterval hot-updates the polling interval (0 = manual, 15, 30, 60).
func (e *Engine) UpdateInterval(intervalMin int) {
	e.mu.Lock()
	e.intervalMin = NormalizeInterval(intervalMin)
	e.mu.Unlock()
	e.signalUpdate()
}

// TriggerNow wakes the scheduler to run an immediate sync.
func (e *Engine) TriggerNow() {
	select {
	case e.triggerCh <- struct{}{}:
	default:
	}
}

// ResetBackoff clears failure streak and auth-halted circuit breaker (e.g. after re-login).
func (e *Engine) ResetBackoff() {
	e.mu.Lock()
	e.failStreak = 0
	e.authHalted = false
	e.mu.Unlock()
	e.signalUpdate()
}

// SetAuthHalted explicitly sets or clears the auth circuit breaker (e.g. restoring
// persisted AuthBrokenReason across app restarts).
func (e *Engine) SetAuthHalted(halted bool) {
	e.mu.Lock()
	e.authHalted = halted
	e.mu.Unlock()
	e.signalUpdate()
}

// AuthHalted reports whether background scheduling is currently halted due to auth failure.
func (e *Engine) AuthHalted() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.authHalted
}

func (e *Engine) signalUpdate() {
	select {
	case e.updateCh <- struct{}{}:
	default:
	}
}

func (e *Engine) recordOutcome(outcome domain.SyncOutcome) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if outcome.AuthRequiresUserAction {
		e.authHalted = true
		e.failStreak++
		return
	}
	if len(outcome.Failures) > 0 {
		e.failStreak++
		return
	}
	e.failStreak = 0
	e.authHalted = false
}

func (e *Engine) nextWait() (time.Duration, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.authHalted || e.intervalMin <= 0 {
		return 0, false
	}
	if e.failStreak > 0 {
		return BackoffDuration(e.failStreak), true
	}
	return time.Duration(e.intervalMin) * time.Minute, true
}

func (e *Engine) loop(ctx context.Context, onResult func(domain.SyncOutcome)) {
	defer func() {
		e.mu.Lock()
		e.running = false
		e.mu.Unlock()
	}()

	var timer *time.Timer
	stopTimer := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer = nil
		}
	}
	defer stopTimer()

	for {
		wait, active := e.nextWait()
		stopTimer()
		var timerCh <-chan time.Time
		if active {
			timer = time.NewTimer(wait)
			timerCh = timer.C
		}

		select {
		case <-ctx.Done():
			return
		case <-e.updateCh:
			continue
		case <-e.triggerCh:
			outcome := e.SyncAll(ctx)
			if onResult != nil {
				onResult(outcome)
			}
		case <-timerCh:
			outcome := e.SyncAll(ctx)
			if onResult != nil {
				onResult(outcome)
			}
		}
	}
}

// ---------------------------------------------------------------- Pure Helpers

// NormalizeInterval maps arbitrary minutes to 0 (manual), 15, 30, or 60.
func NormalizeInterval(min int) int {
	switch {
	case min <= 0:
		return 0
	case min <= 15:
		return 15
	case min <= 30:
		return 30
	default:
		return 60
	}
}

// BackoffDuration computes exponential retry backoff: 30m -> 60m -> 120m (capped).
func BackoffDuration(failStreak int) time.Duration {
	switch {
	case failStreak <= 1:
		return 30 * time.Minute
	case failStreak == 2:
		return 60 * time.Minute
	default:
		return 120 * time.Minute
	}
}

func toSet(ids []string) map[string]struct{} {
	if len(ids) == 0 {
		return nil
	}
	s := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		s[id] = struct{}{}
	}
	return s
}

func replaceCoursesGuarded(ctx context.Context, st *store.Store, xnm, xqm string, courses []domain.Course) error {
	if st == nil {
		return nil
	}
	if len(courses) == 0 {
		if has, err := st.HasCourses(ctx, xnm, xqm); err == nil && has {
			return nil
		}
	}
	return st.ReplaceCourses(ctx, xnm, xqm, courses)
}

func isBlankGradeScore(score string) bool {
	s := strings.TrimSpace(score)
	return s == "" || s == "未出" || s == "—"
}

func diffNewGrades(prev map[string]string, cur []domain.Grade) []domain.Grade {
	if len(prev) == 0 {
		return nil // First-sync baseline suppression
	}
	var out []domain.Grade
	for _, g := range cur {
		if isBlankGradeScore(g.Score) {
			continue
		}
		oldScore, exists := prev[g.ID]
		if !exists || isBlankGradeScore(oldScore) || strings.TrimSpace(oldScore) != strings.TrimSpace(g.Score) {
			out = append(out, g)
		}
	}
	return out
}

func diffNewExams(prev map[string]struct{}, cur []domain.Exam) []domain.Exam {
	if len(prev) == 0 {
		return nil
	}
	var out []domain.Exam
	for _, ex := range cur {
		if _, ok := prev[ex.ID]; !ok {
			out = append(out, ex)
		}
	}
	return out
}

func diffNewMessages(prev map[string]struct{}, cur []domain.JwxtMessage) []domain.JwxtMessage {
	if len(prev) == 0 {
		return nil
	}
	var out []domain.JwxtMessage
	for _, m := range cur {
		if _, ok := prev[m.ID]; !ok {
			out = append(out, m)
		}
	}
	return out
}
