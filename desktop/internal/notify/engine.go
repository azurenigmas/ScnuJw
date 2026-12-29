package notify

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

// EventStore persists deduplication keys for dispatched notifications.
// Decoupled from internal/core/store so the notify package stays lightweight.
type EventStore interface {
	IsEventNotified(ctx context.Context, key string) (bool, error)
	RecordEventNotified(ctx context.Context, key, kind, refID, stage string) error
}

// sectionStartTimes maps SCNU class section numbers (1..11) to start clock times.
var sectionStartTimes = map[int][2]int{
	1:  {8, 30},
	2:  {9, 20},
	3:  {10, 20},
	4:  {11, 10},
	5:  {14, 30},
	6:  {15, 20},
	7:  {16, 20},
	8:  {17, 10},
	9:  {19, 0},
	10: {19, 50},
	11: {20, 40},
}

// SectionStartTime returns the start hour and minute for a 1-based SCNU section.
func SectionStartTime(section int) (hour, min int, ok bool) {
	hm, exists := sectionStartTimes[section]
	if !exists {
		return 0, 0, false
	}
	return hm[0], hm[1], true
}

// Engine applies notification rules, aggregation, and deduplication policy.
type Engine struct {
	backend Backend
	store   EventStore
	logger  *slog.Logger
	NowFunc func() time.Time
}

func NewEngine(backend Backend, store EventStore, logger *slog.Logger) *Engine {
	return &Engine{
		backend: backend,
		store:   store,
		logger:  logger,
	}
}

func (e *Engine) now() time.Time {
	if e.NowFunc != nil {
		return e.NowFunc()
	}
	return time.Now()
}

func (e *Engine) log() *slog.Logger {
	if e.logger != nil {
		return e.logger
	}
	return slog.Default()
}

func (e *Engine) isNotified(ctx context.Context, key string) (bool, error) {
	if e.store == nil || key == "" {
		return false, nil
	}
	return e.store.IsEventNotified(ctx, key)
}

func (e *Engine) record(ctx context.Context, key, kind, refID, stage string) error {
	if e.store == nil || key == "" {
		return nil
	}
	return e.store.RecordEventNotified(ctx, key, kind, refID, stage)
}

func (e *Engine) send(ctx context.Context, _ time.Time, msg Message, settings domain.Settings) error {
	if e.backend == nil {
		return errors.New("notify: backend is nil")
	}
	if msg.Kind != KindAuth && !settings.NotifyEnabled {
		return nil
	}
	return e.backend.Send(ctx, msg)
}

// DispatchDiff dispatches notifications for newly discovered sync items.
func (e *Engine) DispatchDiff(ctx context.Context, diff domain.SyncDiff, settings domain.Settings) error {
	if diff.IsEmpty() || !settings.NotifyEnabled {
		return nil
	}
	now := e.now()
	var errs []error

	if settings.NotifyGrades {
		if err := e.dispatchGrades(ctx, now, diff.NewGrades, settings); err != nil {
			errs = append(errs, err)
		}
	}
	if settings.NotifyMoodle {
		if err := e.dispatchAnnouncements(ctx, now, diff.NewAnnouncements, settings); err != nil {
			errs = append(errs, err)
		}
	}
	if settings.NotifyMessages {
		if err := e.dispatchMessages(ctx, now, diff.NewMessages, settings); err != nil {
			errs = append(errs, err)
		}
	}
	if settings.NotifyExams {
		if err := e.dispatchExams(ctx, now, diff.NewExams, settings); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func gradeDedupKey(g domain.Grade) string {
	if strings.TrimSpace(g.ID) != "" {
		return "grade:" + strings.TrimSpace(g.ID)
	}
	return "grade:" + shortDigest(g.Name, g.Score, g.XNM, g.XQM)
}

func (e *Engine) dispatchGrades(ctx context.Context, now time.Time, grades []domain.Grade, settings domain.Settings) error {
	if len(grades) == 0 {
		return nil
	}
	var unseen []domain.Grade
	var keys []string
	for _, g := range grades {
		key := gradeDedupKey(g)
		seen, err := e.isNotified(ctx, key)
		if err != nil {
			e.log().Warn("notify: check grade dedup failed", "key", key, "err", err)
			continue
		}
		if seen {
			continue
		}
		unseen = append(unseen, g)
		keys = append(keys, key)
	}
	if len(unseen) == 0 {
		return nil
	}

	var title, body string
	if len(unseen) == 1 {
		g := unseen[0]
		title = "成绩更新"
		if g.Name != "" && g.Score != "" {
			body = g.Name + " · " + g.Score
		} else if g.Name != "" {
			body = g.Name
		} else {
			body = g.Score
		}
	} else {
		title = fmt.Sprintf("成绩更新 · %d 门", len(unseen))
		limit := min(len(unseen), 5)
		parts := make([]string, 0, limit+1)
		for _, g := range unseen[:limit] {
			if g.Score != "" {
				parts = append(parts, g.Name+" "+g.Score)
			} else {
				parts = append(parts, g.Name)
			}
		}
		if len(unseen) > limit {
			parts = append(parts, fmt.Sprintf("等 %d 门", len(unseen)))
		}
		body = strings.Join(parts, "、")
	}

	msg := Message{
		ID:          "grades",
		Group:       "grades",
		Kind:        KindGrade,
		Priority:    PriorityNormal,
		Title:       title,
		Body:        body,
		DeepLink:    BuildDeepLink("grades", ""),
		ActionLabel: "查看成绩",
	}
	if err := e.send(ctx, now, msg, settings); err != nil {
		return err
	}
	var errs []error
	for i, g := range unseen {
		if err := e.record(ctx, keys[i], string(KindGrade), g.ID, "new"); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (e *Engine) dispatchAnnouncements(ctx context.Context, now time.Time, anns []domain.Announcement, settings domain.Settings) error {
	if len(anns) == 0 {
		return nil
	}
	type courseGroup struct {
		courseID   int64
		courseName string
		items      []domain.Announcement
		keys       []string
	}
	var order []int64
	groups := make(map[int64]*courseGroup)

	for _, a := range anns {
		key := "announce:" + strings.TrimSpace(a.ID)
		if strings.TrimSpace(a.ID) == "" {
			key = "announce:" + shortDigest(strconv.FormatInt(a.CourseID, 10), a.Subject, strconv.FormatInt(a.Created, 10))
		}
		seen, err := e.isNotified(ctx, key)
		if err != nil {
			e.log().Warn("notify: check announcement dedup failed", "key", key, "err", err)
			continue
		}
		if seen {
			continue
		}
		g, exists := groups[a.CourseID]
		if !exists {
			g = &courseGroup{
				courseID:   a.CourseID,
				courseName: a.CourseName,
			}
			groups[a.CourseID] = g
			order = append(order, a.CourseID)
		}
		g.items = append(g.items, a)
		g.keys = append(g.keys, key)
	}

	var errs []error
	for _, cid := range order {
		g := groups[cid]
		title := g.courseName
		if title == "" {
			title = "课程公告"
		}
		var body string
		if len(g.items) == 1 {
			body = g.items[0].Subject
		} else {
			body = fmt.Sprintf("%d 条新公告", len(g.items))
			if g.items[0].Subject != "" {
				body += " · " + g.items[0].Subject
			}
		}
		msg := Message{
			ID:          fmt.Sprintf("announce:course:%d", g.courseID),
			Group:       "announcement",
			Kind:        KindAnnouncement,
			Priority:    PrioritySilent,
			Title:       title,
			Body:        body,
			DeepLink:    BuildDeepLink("course", strconv.FormatInt(g.courseID, 10)),
			ActionLabel: "打开",
		}
		if err := e.send(ctx, now, msg, settings); err != nil {
			errs = append(errs, err)
			continue
		}
		for i, a := range g.items {
			if err := e.record(ctx, g.keys[i], string(KindAnnouncement), a.ID, "new"); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func (e *Engine) dispatchMessages(ctx context.Context, now time.Time, msgs []domain.JwxtMessage, settings domain.Settings) error {
	var errs []error
	for _, m := range msgs {
		refID := strings.TrimSpace(m.ID)
		if refID == "" {
			refID = shortDigest(m.Title, m.Content, m.CreatedAt)
		}
		key := "msg:" + refID
		seen, err := e.isNotified(ctx, key)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if seen {
			continue
		}
		title := strings.TrimSpace(m.Title)
		if title == "" {
			title = "教务消息"
		}
		msg := Message{
			ID:          key,
			Group:       "message",
			Kind:        KindMessage,
			Priority:    PriorityNormal,
			Title:       title,
			Body:        truncateText(strings.TrimSpace(m.Content), 140),
			DeepLink:    BuildDeepLink("inbox", ""),
			ActionLabel: "查看",
		}
		if err := e.send(ctx, now, msg, settings); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := e.record(ctx, key, string(KindMessage), refID, "new"); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (e *Engine) dispatchExams(ctx context.Context, now time.Time, exams []domain.Exam, settings domain.Settings) error {
	var errs []error
	for _, ex := range exams {
		refID := strings.TrimSpace(ex.ID)
		if refID == "" {
			refID = shortDigest(ex.Name, ex.TimeText, ex.Location)
		}
		key := "exam:" + refID
		seen, err := e.isNotified(ctx, key)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if seen {
			continue
		}
		bodyParts := make([]string, 0, 3)
		if s := strings.TrimSpace(ex.TimeText); s != "" {
			bodyParts = append(bodyParts, s)
		}
		if s := strings.TrimSpace(ex.Location); s != "" {
			bodyParts = append(bodyParts, s)
		}
		if s := strings.TrimSpace(ex.Seat); s != "" {
			bodyParts = append(bodyParts, "座位 "+s)
		}
		title := strings.TrimSpace(ex.Name)
		if title == "" {
			title = "考试安排"
		} else {
			title = "考试 · " + title
		}
		msg := Message{
			ID:          key,
			Group:       "exam",
			Kind:        KindDeadline,
			Priority:    PriorityNormal,
			Title:       title,
			Body:        strings.Join(bodyParts, " · "),
			DeepLink:    BuildDeepLink("grades", ""),
			ActionLabel: "查看",
		}
		if err := e.send(ctx, now, msg, settings); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := e.record(ctx, key, string(KindDeadline), refID, "exam"); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// CheckDeadlines sends T-24h (silent) and T-2h (reminder) notifications for
// upcoming unsubmitted assignments and closing quizzes.
func (e *Engine) CheckDeadlines(
	ctx context.Context,
	now time.Time,
	assignments []domain.Assignment,
	quizzes []domain.Quiz,
	settings domain.Settings,
) error {
	if !settings.NotifyEnabled || !settings.NotifyMoodle {
		return nil
	}
	var errs []error

	for _, a := range assignments {
		if a.Submitted || a.DueDate <= 0 {
			continue
		}
		due := time.UnixMilli(a.DueDate).In(now.Location())
		stage, priority, ok := deadlineStage(due.Sub(now))
		if !ok {
			continue
		}
		key := fmt.Sprintf("assign:%s:%s", a.ID, stage)
		seen, err := e.isNotified(ctx, key)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if seen {
			continue
		}
		bodyParts := make([]string, 0, 3)
		if s := strings.TrimSpace(a.CourseName); s != "" {
			bodyParts = append(bodyParts, s)
		}
		bodyParts = append(bodyParts, formatRemaining(due.Sub(now)))
		bodyParts = append(bodyParts, "截止 "+due.Format("01-02 15:04"))

		msg := Message{
			ID:          "assign:" + a.ID,
			Group:       "deadline",
			Kind:        KindDeadline,
			Priority:    priority,
			Title:       a.Name,
			Body:        strings.Join(bodyParts, " · "),
			DeepLink:    BuildDeepLink("assign", a.ID),
			ActionLabel: "打开",
		}
		if err := e.send(ctx, now, msg, settings); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := e.record(ctx, key, string(KindDeadline), a.ID, stage); err != nil {
			errs = append(errs, err)
		}
	}

	for _, q := range quizzes {
		if q.CloseDate <= 0 {
			continue
		}
		due := time.UnixMilli(q.CloseDate).In(now.Location())
		stage, priority, ok := deadlineStage(due.Sub(now))
		if !ok {
			continue
		}
		key := fmt.Sprintf("quiz:%s:%s", q.ID, stage)
		seen, err := e.isNotified(ctx, key)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if seen {
			continue
		}
		bodyParts := make([]string, 0, 3)
		if s := strings.TrimSpace(q.CourseName); s != "" {
			bodyParts = append(bodyParts, s)
		}
		bodyParts = append(bodyParts, formatRemaining(due.Sub(now)))
		bodyParts = append(bodyParts, "截止 "+due.Format("01-02 15:04"))

		msg := Message{
			ID:          "quiz:" + q.ID,
			Group:       "deadline",
			Kind:        KindDeadline,
			Priority:    priority,
			Title:       q.Name,
			Body:        strings.Join(bodyParts, " · "),
			DeepLink:    BuildDeepLink("course", strconv.FormatInt(q.CourseID, 10)),
			ActionLabel: "打开",
		}
		if err := e.send(ctx, now, msg, settings); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := e.record(ctx, key, string(KindDeadline), q.ID, stage); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func deadlineStage(rem time.Duration) (stage string, priority Priority, ok bool) {
	if rem <= 0 {
		return "", PrioritySilent, false
	}
	if rem <= 2*time.Hour {
		return "2h", PriorityReminder, true
	}
	if rem <= 24*time.Hour {
		return "24h", PrioritySilent, true
	}
	return "", PrioritySilent, false
}

// CheckUpcomingClasses sends silent reminders within 15 minutes before class start.
func (e *Engine) CheckUpcomingClasses(
	ctx context.Context,
	now time.Time,
	currentWeek int,
	courses []domain.Course,
	settings domain.Settings,
) error {
	if !settings.NotifyEnabled || !settings.ClassReminder {
		return nil
	}
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	dateStr := now.Format("2006-01-02")

	var errs []error
	for _, c := range courses {
		if c.DayOfWeek != weekday {
			continue
		}
		if currentWeek > 0 && c.WeekMask != 0 {
			if (c.WeekMask & (1 << (currentWeek - 1))) == 0 {
				continue
			}
		}
		h, m, ok := SectionStartTime(c.StartSection)
		if !ok {
			continue
		}
		start := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
		rem := start.Sub(now)
		if rem <= 0 || rem > 15*time.Minute {
			continue
		}
		id := fmt.Sprintf("class:%s:%s:%d", c.ID, dateStr, c.StartSection)
		seen, err := e.isNotified(ctx, id)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if seen {
			continue
		}
		bodyParts := []string{fmt.Sprintf("%02d:%02d", h, m)}
		if room := strings.TrimSpace(c.Room); room != "" {
			bodyParts = append(bodyParts, room)
		}
		msg := Message{
			ID:          id,
			Group:       "class",
			Kind:        KindClass,
			Priority:    PrioritySilent,
			Title:       c.Name,
			Body:        strings.Join(bodyParts, " · "),
			DeepLink:    BuildDeepLink("timetable", ""),
			ActionLabel: "课表",
		}
		if err := e.send(ctx, now, msg, settings); err != nil {
			errs = append(errs, err)
			continue
		}
		if err := e.record(ctx, id, string(KindClass), c.ID, "15m"); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// NotifyAuthExpired sends a single replaceable auth-expiry notification.
// Auth notifications always bypass NotifyEnabled settings.
func (e *Engine) NotifyAuthExpired(ctx context.Context, reason string) error {
	body := strings.TrimSpace(reason)
	if body == "" {
		body = "登录状态已失效，请重新登录"
	}
	msg := Message{
		ID:          "auth",
		Group:       "auth",
		Kind:        KindAuth,
		Priority:    PriorityNormal,
		Title:       "需要重新登录",
		Body:        body,
		DeepLink:    BuildDeepLink("login", ""),
		ActionLabel: "重新登录",
	}
	return e.send(ctx, e.now(), msg, domain.Settings{})
}

func formatRemaining(rem time.Duration) string {
	if rem < time.Minute {
		return "不足 1 分钟"
	}
	totalMin := int(rem.Minutes())
	if totalMin < 60 {
		return fmt.Sprintf("剩余 %d 分钟", totalMin)
	}
	hours := totalMin / 60
	mins := totalMin % 60
	if mins == 0 {
		return fmt.Sprintf("剩余 %d 小时", hours)
	}
	return fmt.Sprintf("剩余 %d 小时 %d 分钟", hours, mins)
}

func shortDigest(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func truncateText(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}
