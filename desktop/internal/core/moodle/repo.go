package moodle

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/core/session"
	"github.com/azurenigmas/scnujw/desktop/internal/core/store"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

// Section identifies a Moodle subsection whose error state is tracked independently.
type Section string

const (
	SectionFiles         Section = "files"
	SectionAnnouncements Section = "announcements"
)

var (
	htmlTagRe   = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>|<style[^>]*>.*?</style>|<[^>]+>`)
	htmlSpaceRe = regexp.MustCompile(`\s+`)
)

// Repository syncs Moodle courses, assignments, submissions, quizzes, announcements, and files into Store.
type Repository struct {
	api     *API
	store   *store.Store
	session *session.Manager
	mu      sync.RWMutex
	secErrs map[Section]string
}

// NewRepository constructs a Moodle Repository.
func NewRepository(api *API, st *store.Store, sess *session.Manager) *Repository {
	return &Repository{
		api:     api,
		store:   st,
		session: sess,
		secErrs: make(map[Section]string),
	}
}

// SectionErrors returns a copy of errors recorded during the last Refresh.
func (r *Repository) SectionErrors() map[Section]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[Section]string, len(r.secErrs))
	for k, v := range r.secErrs {
		out[k] = v
	}
	return out
}

func (r *Repository) setSectionErrors(m map[Section]string) {
	r.mu.Lock()
	r.secErrs = m
	r.mu.Unlock()
}

// Refresh syncs Moodle data into Store and returns newly discovered assignments/announcements.
// Desktop relies solely on the mobile app's wstoken and NEVER generates or resets tokens.
// Individual subsection failures (quizzes/announcements/files) preserve cached DB rows.
func (r *Repository) Refresh(ctx context.Context) (domain.SyncDiff, error) {
	if r.api.Token() == "" {
		return domain.SyncDiff{}, errors.New("尚未绑定手机端砺儒云密钥，请在「设置 / 插件」中导入手机端密钥")
	}
	diff, err := r.fetchAndStore(ctx)
	if err == nil {
		return diff, nil
	}
	low := strings.ToLower(err.Error())
	if strings.Contains(low, "invalidtoken") || strings.Contains(low, "invalid token") {
		return domain.SyncDiff{}, errors.New("砺儒云密钥已失效，请在手机端刷新后重新导入到电脑端")
	}
	return domain.SyncDiff{}, err
}

func (r *Repository) fetchAndStore(ctx context.Context) (domain.SyncDiff, error) {
	rawInfo, err := r.api.Call(ctx, "core_webservice_get_site_info", nil)
	if err != nil {
		return domain.SyncDiff{}, err
	}
	siteInfo := decodeObj(rawInfo)
	if siteInfo == nil {
		return domain.SyncDiff{}, errors.New("砺儒云站点信息解析失败")
	}
	userID := mLong(siteInfo, "userid")
	if full := mText(siteInfo, "fullname"); full != "" && r.session.Vault() != nil {
		_ = r.session.Vault().SetStudentName(full)
	}

	courses, err := r.fetchCurrentCourses(ctx, userID)
	if err != nil {
		return domain.SyncDiff{}, err
	}
	names := make(map[int64]string, len(courses))
	courseParams := url.Values{}
	for i, c := range courses {
		names[c.ID] = c.FullName
		courseParams.Add(fmt.Sprintf("courseids[%d]", i), strconv.FormatInt(c.ID, 10))
	}

	termStartMs := currentTermStartMillis()

	var assignments []domain.Assignment
	if len(courses) > 0 {
		assignments, err = r.fetchAssignments(ctx, courseParams, names, termStartMs)
		if err != nil {
			return domain.SyncDiff{}, err
		}
	}

	// Fetch quizzes, announcements, and files concurrently; on error preserve cached rows.
	var (
		wg            sync.WaitGroup
		quizzes       []domain.Quiz
		quizzesErr    error
		announcements []domain.Announcement
		annErr        error
		files         []domain.MoodleFile
		filesErr      error
	)

	wg.Add(3)
	go func() {
		defer wg.Done()
		if len(courses) == 0 {
			return
		}
		quizzes, quizzesErr = r.fetchQuizzes(ctx, courseParams, names, termStartMs)
	}()
	go func() {
		defer wg.Done()
		if len(courses) == 0 {
			return
		}
		announcements, annErr = r.fetchAnnouncements(ctx, courseParams, names, termStartMs)
	}()
	go func() {
		defer wg.Done()
		if len(courses) == 0 {
			return
		}
		files, filesErr = r.fetchFiles(ctx, courses)
	}()
	wg.Wait()

	if quizzesErr != nil && r.store != nil {
		if old, err := r.store.ListQuizzes(ctx); err == nil {
			quizzes = old
		}
	}
	if len(announcements) == 0 && annErr != nil && r.store != nil {
		if old, err := r.store.ListAnnouncements(ctx); err == nil {
			announcements = old
		}
	}
	if len(files) == 0 && filesErr != nil && r.store != nil {
		if old, err := r.store.ListMoodleFiles(ctx); err == nil {
			files = old
		}
	}

	prevAssignIDs := make(map[string]struct{})
	prevAnnIDs := make(map[string]struct{})
	if r.store != nil {
		if ids, err := r.store.AssignmentIDs(ctx); err == nil {
			for _, id := range ids {
				prevAssignIDs[id] = struct{}{}
			}
		}
		if ids, err := r.store.AnnouncementIDs(ctx); err == nil {
			for _, id := range ids {
				prevAnnIDs[id] = struct{}{}
			}
		}
		if err := r.store.ReplaceMoodleAll(ctx, courses, assignments, announcements, quizzes, files); err != nil {
			return domain.SyncDiff{}, err
		}
	}

	errs := make(map[Section]string)
	if annErr != nil {
		errs[SectionAnnouncements] = annErr.Error()
	} else if quizzesErr != nil {
		errs[SectionAnnouncements] = quizzesErr.Error()
	}
	if filesErr != nil {
		errs[SectionFiles] = filesErr.Error()
	}
	r.setSectionErrors(errs)

	var diff domain.SyncDiff
	if len(prevAssignIDs) > 0 {
		for _, a := range assignments {
			if _, ok := prevAssignIDs[a.ID]; !ok {
				diff.NewAssignments = append(diff.NewAssignments, a)
			}
		}
	}
	if len(prevAnnIDs) > 0 {
		for _, a := range announcements {
			if _, ok := prevAnnIDs[a.ID]; !ok {
				diff.NewAnnouncements = append(diff.NewAnnouncements, a)
			}
		}
	}
	return diff, nil
}

func (r *Repository) fetchCurrentCourses(ctx context.Context, userID int64) ([]domain.MoodleCourse, error) {
	p := url.Values{}
	p.Set("classification", "inprogress")
	p.Set("limit", "0")
	p.Set("offset", "0")
	if raw, err := r.api.Call(ctx, "core_course_get_enrolled_courses_by_timeline_classification", p); err == nil {
		if obj := decodeObj(raw); obj != nil {
			if arr := mArr(obj, "courses"); len(arr) > 0 {
				if parsed := parseCourses(arr, false); len(parsed) > 0 {
					return limitCourses(parsed, 24), nil
				}
			}
		}
	}

	p2 := url.Values{}
	p2.Set("userid", strconv.FormatInt(userID, 10))
	p2.Set("returnusercount", "0")
	rawAll, err := r.api.Call(ctx, "core_enrol_get_users_courses", p2)
	if err != nil {
		return nil, err
	}
	all := decodeArr(rawAll)
	if all == nil {
		return nil, errors.New("无法读取砺儒云课程")
	}
	if filtered := parseCourses(all, true); len(filtered) > 0 {
		return limitCourses(filtered, 24), nil
	}

	// Fallback: recently accessed courses
	objs := make([]map[string]any, 0, len(all))
	for _, el := range all {
		if m, ok := el.(map[string]any); ok {
			objs = append(objs, m)
		}
	}
	sort.Slice(objs, func(i, j int) bool {
		return mLong(objs[i], "lastaccess") > mLong(objs[j], "lastaccess")
	})
	var fallback []domain.MoodleCourse
	for _, m := range objs {
		if c, ok := toCourse(m); ok {
			fallback = append(fallback, c)
		}
	}
	return limitCourses(fallback, 12), nil
}

func parseCourses(arr []any, filterByTerm bool) []domain.MoodleCourse {
	nowSec := time.Now().Unix()
	termStartSec := currentTermStartMillis() / 1000
	seen := make(map[int64]struct{})
	var out []domain.MoodleCourse
	for _, el := range arr {
		item, ok := el.(map[string]any)
		if !ok {
			continue
		}
		hid := mText(item, "hidden")
		if hid == "1" || hid == "true" {
			continue
		}
		if filterByTerm {
			start := mLong(item, "startdate")
			end := mLong(item, "enddate")
			started := start >= 1 && start <= nowSec
			notEnded := end == 0 || end >= nowSec-14*24*3600
			thisTerm := start >= termStartSec-45*24*3600
			if !(started && notEnded && thisTerm) {
				continue
			}
		}
		c, ok := toCourse(item)
		if !ok {
			continue
		}
		if _, dup := seen[c.ID]; dup {
			continue
		}
		seen[c.ID] = struct{}{}
		out = append(out, c)
	}
	return out
}

func toCourse(item map[string]any) (domain.MoodleCourse, bool) {
	id := mLong(item, "id")
	if id <= 1 {
		return domain.MoodleCourse{}, false
	}
	return domain.MoodleCourse{
		ID:        id,
		FullName:  mText(item, "fullname", "displayname"),
		ShortName: mText(item, "shortname"),
	}, true
}

func (r *Repository) fetchAssignments(ctx context.Context, courseParams url.Values, names map[int64]string, termStartMs int64) ([]domain.Assignment, error) {
	raw, err := r.api.Call(ctx, "mod_assign_get_assignments", courseParams)
	if err != nil {
		return nil, err
	}
	root := decodeObj(raw)
	coursesArr := mArr(root, "courses")
	if coursesArr == nil {
		return nil, errors.New("无法读取砺儒云作业")
	}

	type baseAssign struct {
		a      domain.Assignment
		opened int64
	}
	var relevant []domain.Assignment
	for _, ce := range coursesArr {
		cObj, ok := ce.(map[string]any)
		if !ok {
			continue
		}
		courseID := mLong(cObj, "id")
		courseName := names[courseID]
		if courseName == "" {
			courseName = mText(cObj, "fullname")
		}
		for _, ae := range mArr(cObj, "assignments") {
			aObj, ok := ae.(map[string]any)
			if !ok {
				continue
			}
			assignID := mLong(aObj, "id")
			if assignID == 0 {
				continue
			}
			due := secondsToMillis(mLong(aObj, "duedate"))
			opened := secondsToMillis(mLong(aObj, "allowsubmissionsfromdate"))
			if due > 0 && due < termStartMs {
				continue
			}
			if due == 0 && opened > 0 && opened < termStartMs {
				continue
			}
			intro := mText(aObj, "intro")
			if mLong(aObj, "introformat") != 2 {
				intro = plainText(intro)
			}
			atts := r.parseAttachments(assignID, aObj)
			attJSON := "[]"
			if len(atts) > 0 {
				if b, err := json.Marshal(atts); err == nil {
					attJSON = string(b)
				}
			}
			relevant = append(relevant, domain.Assignment{
				ID:              fmt.Sprintf("assign-%d", assignID),
				CourseID:        courseID,
				CourseName:      courseName,
				Name:            mText(aObj, "name"),
				Intro:           strings.TrimSpace(intro),
				DueDate:         due,
				AttachmentsJSON: attJSON,
				Attachments:     atts,
			})
		}
	}

	sort.Slice(relevant, func(i, j int) bool {
		di, dj := relevant[i].DueDate, relevant[j].DueDate
		if di == 0 {
			di = 1 << 62
		}
		if dj == 0 {
			dj = 1 << 62
		}
		return di < dj
	})
	if len(relevant) > 60 {
		relevant = relevant[:60]
	}

	// Fetch submission status concurrently (max 6 in flight).
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i := range relevant {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			relevant[idx] = r.enrichStatus(ctx, relevant[idx])
		}(i)
	}
	wg.Wait()
	return relevant, nil
}

func (r *Repository) parseAttachments(assignID int64, aObj map[string]any) []domain.AssignmentAttachment {
	rawList := append(mArr(aObj, "introattachments"), mArr(aObj, "introfiles")...)
	seen := make(map[string]struct{})
	var out []domain.AssignmentAttachment
	for _, el := range rawList {
		fObj, ok := el.(map[string]any)
		if !ok {
			continue
		}
		normURL := r.api.AssignmentFileURL(mText(fObj, "fileurl"))
		name := mText(fObj, "filename")
		if normURL == "" || name == "" {
			continue
		}
		if _, dup := seen[normURL]; dup {
			continue
		}
		seen[normURL] = struct{}{}
		sum := sha1.Sum([]byte(normURL))
		out = append(out, domain.AssignmentAttachment{
			ID:       fmt.Sprintf("attachment-%d-%s", assignID, hex.EncodeToString(sum[:8])),
			Name:     name,
			URL:      normURL,
			Size:     mLong(fObj, "filesize"),
			MimeType: mText(fObj, "mimetype"),
		})
	}
	return out
}

func (r *Repository) enrichStatus(ctx context.Context, a domain.Assignment) domain.Assignment {
	assignID := strings.TrimPrefix(a.ID, "assign-")
	p := url.Values{}
	p.Set("assignid", assignID)
	raw, err := r.api.Call(ctx, "mod_assign_get_submission_status", p)
	if err != nil {
		return a
	}
	root := decodeObj(raw)
	lastAttempt := mObj(root, "lastattempt")
	sub := mObj(lastAttempt, "submission")
	if mText(sub, "status") == "" {
		sub = mObj(lastAttempt, "teamsubmission")
	}
	subStatus := mText(sub, "status")
	gradingStatus := mText(lastAttempt, "gradingstatus")
	feedback := mObj(root, "feedback")
	gradeText := plainText(mText(feedback, "gradefordisplay"))

	a.Submitted = strings.EqualFold(subStatus, "submitted")
	a.Graded = strings.EqualFold(gradingStatus, "graded") || gradeText != ""
	a.GradeText = gradeText
	return a
}

func (r *Repository) fetchQuizzes(ctx context.Context, courseParams url.Values, names map[int64]string, termStartMs int64) ([]domain.Quiz, error) {
	raw, err := r.api.Call(ctx, "mod_quiz_get_quizzes_by_courses", courseParams)
	if err != nil {
		return nil, err
	}
	quizzes := mArr(decodeObj(raw), "quizzes")
	var out []domain.Quiz
	for _, el := range quizzes {
		item, ok := el.(map[string]any)
		if !ok {
			continue
		}
		id := mLong(item, "id")
		if id == 0 {
			continue
		}
		closeDate := secondsToMillis(mLong(item, "timeclose"))
		if closeDate > 0 && closeDate < termStartMs {
			continue
		}
		courseID := mLong(item, "course")
		cName := names[courseID]
		if cName == "" {
			cName = mText(item, "coursename")
		}
		out = append(out, domain.Quiz{
			ID:         fmt.Sprintf("quiz-%d", id),
			CourseID:   courseID,
			CourseName: cName,
			Name:       mText(item, "name"),
			OpenDate:   secondsToMillis(mLong(item, "timeopen")),
			CloseDate:  closeDate,
		})
	}
	return out, nil
}

func (r *Repository) fetchAnnouncements(ctx context.Context, courseParams url.Values, names map[int64]string, termStartMs int64) ([]domain.Announcement, error) {
	raw, err := r.api.Call(ctx, "mod_forum_get_forums_by_courses", courseParams)
	if err != nil {
		return nil, err
	}
	forumsArr := decodeArr(raw)
	if forumsArr == nil {
		return nil, errors.New("无法读取课程公告列表")
	}

	type forumRef struct {
		id       int64
		courseID int64
		kind     string
	}
	var allForums, newsForums []forumRef
	for _, el := range forumsArr {
		f, ok := el.(map[string]any)
		if !ok {
			continue
		}
		id := mLong(f, "id")
		if id == 0 {
			continue
		}
		ref := forumRef{id: id, courseID: mLong(f, "course"), kind: mText(f, "type")}
		allForums = append(allForums, ref)
		if strings.EqualFold(ref.kind, "news") {
			newsForums = append(newsForums, ref)
		}
	}
	targets := newsForums
	if len(targets) == 0 {
		targets = allForums
	}
	if len(targets) > 12 {
		targets = targets[:12]
	}

	type res struct {
		courseID int64
		items    []domain.Announcement
		err      error
	}
	results := make([]res, len(targets))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, f := range targets {
		wg.Add(1)
		go func(idx int, fr forumRef) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				results[idx] = res{courseID: fr.courseID, err: ctx.Err()}
				return
			}
			defer func() { <-sem }()
			items, derr := r.discussionsOf(ctx, fr.id, fr.courseID, names)
			results[idx] = res{courseID: fr.courseID, items: items, err: derr}
		}(i, f)
	}
	wg.Wait()

	failedCourses := make(map[int64]bool)
	var firstErr error
	var combined []domain.Announcement
	for _, x := range results {
		if x.err != nil {
			failedCourses[x.courseID] = true
			if firstErr == nil {
				firstErr = x.err
			}
		} else {
			combined = append(combined, x.items...)
		}
	}
	if len(failedCourses) > 0 && r.store != nil {
		if cached, err := r.store.ListAnnouncements(ctx); err == nil {
			for _, c := range cached {
				if failedCourses[c.CourseID] {
					combined = append(combined, c)
				}
			}
		}
	}

	seen := make(map[string]struct{})
	out := make([]domain.Announcement, 0, len(combined))
	for _, a := range combined {
		if a.Created > 0 && a.Created < termStartMs {
			continue
		}
		if _, dup := seen[a.ID]; dup {
			continue
		}
		seen[a.ID] = struct{}{}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	if len(out) > 40 {
		out = out[:40]
	}
	return out, firstErr
}

func (r *Repository) discussionsOf(ctx context.Context, forumID, courseID int64, names map[int64]string) ([]domain.Announcement, error) {
	p := url.Values{}
	p.Set("forumid", strconv.FormatInt(forumID, 10))
	p.Set("page", "0")
	p.Set("perpage", "10")
	raw, err := r.api.Call(ctx, "mod_forum_get_forum_discussions", p)
	if err != nil {
		return nil, err
	}
	discussions := mArr(decodeObj(raw), "discussions")
	if discussions == nil {
		return nil, errors.New("无法读取课程公告")
	}
	var out []domain.Announcement
	for i, el := range discussions {
		if i >= 10 {
			break
		}
		d, ok := el.(map[string]any)
		if !ok {
			continue
		}
		id := mLong(d, "discussion")
		if id == 0 {
			id = mLong(d, "id")
		}
		if id == 0 {
			continue
		}
		msg := plainText(mText(d, "message"))
		if run := []rune(msg); len(run) > 600 {
			msg = string(run[:600])
		}
		out = append(out, domain.Announcement{
			ID:         fmt.Sprintf("disc-%d", id),
			CourseID:   courseID,
			CourseName: names[courseID],
			Subject:    mText(d, "name", "subject"),
			Author:     mText(d, "userfullname"),
			Created:    secondsToMillis(mLong(d, "created", "timemodified")),
			Message:    msg,
		})
	}
	return out, nil
}

func (r *Repository) fetchFiles(ctx context.Context, courses []domain.MoodleCourse) ([]domain.MoodleFile, error) {
	targets := limitCourses(courses, 16)
	type res struct {
		courseID int64
		items    []domain.MoodleFile
		err      error
	}
	results := make([]res, len(targets))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, c := range targets {
		wg.Add(1)
		go func(idx int, course domain.MoodleCourse) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				results[idx] = res{courseID: course.ID, err: ctx.Err()}
				return
			}
			defer func() { <-sem }()
			items, ferr := r.filesOf(ctx, course)
			results[idx] = res{courseID: course.ID, items: items, err: ferr}
		}(i, c)
	}
	wg.Wait()

	failedCourses := make(map[int64]bool)
	var firstErr error
	var combined []domain.MoodleFile
	for _, x := range results {
		if x.err != nil {
			failedCourses[x.courseID] = true
			if firstErr == nil {
				firstErr = x.err
			}
		} else {
			combined = append(combined, x.items...)
		}
	}
	if len(failedCourses) > 0 && r.store != nil {
		if cached, err := r.store.ListMoodleFiles(ctx); err == nil {
			for _, f := range cached {
				if failedCourses[f.CourseID] {
					combined = append(combined, f)
				}
			}
		}
	}
	seen := make(map[string]struct{})
	out := make([]domain.MoodleFile, 0, len(combined))
	for _, f := range combined {
		if _, dup := seen[f.ID]; dup {
			continue
		}
		seen[f.ID] = struct{}{}
		out = append(out, f)
		if len(out) >= 240 {
			break
		}
	}
	return out, firstErr
}

func (r *Repository) filesOf(ctx context.Context, course domain.MoodleCourse) ([]domain.MoodleFile, error) {
	p := url.Values{}
	p.Set("courseid", strconv.FormatInt(course.ID, 10))
	raw, err := r.api.Call(ctx, "core_course_get_contents", p)
	if err != nil {
		return nil, err
	}
	sections := decodeArr(raw)
	if sections == nil {
		return nil, errors.New("无法读取课程课件")
	}
	var out []domain.MoodleFile
	for _, se := range sections {
		sec, ok := se.(map[string]any)
		if !ok {
			continue
		}
		secName := mText(sec, "name")
		for _, me := range mArr(sec, "modules") {
			mod, ok := me.(map[string]any)
			if !ok {
				continue
			}
			modName := mText(mod, "modname")
			if modName != "resource" && modName != "folder" {
				continue
			}
			for _, fe := range mArr(mod, "contents") {
				f, ok := fe.(map[string]any)
				if !ok {
					continue
				}
				ft := mText(f, "type")
				if ft != "" && ft != "file" {
					continue
				}
				rawURL := mText(f, "fileurl")
				if rawURL == "" {
					continue
				}
				fileName := mText(f, "filename")
				sum := sha1.Sum([]byte(mText(f, "filepath") + fileName + rawURL))
				section := secName
				if section == "" {
					section = mText(mod, "name")
				}
				out = append(out, domain.MoodleFile{
					ID:         fmt.Sprintf("file-%d-%s", course.ID, hex.EncodeToString(sum[:8])),
					CourseID:   course.ID,
					CourseName: course.FullName,
					Section:    section,
					FileName:   fileName,
					FileURL:    r.api.WithToken(rawURL),
					Size:       mLong(f, "filesize"),
					MimeType:   mText(f, "mimetype"),
				})
			}
		}
	}
	return out, nil
}

// ---------------------------------------------------------------- Helpers

func currentTermStartMillis() int64 {
	start := jwxt.DefaultTermStart(jwxt.CurrentTerm(time.Now())).AddDate(0, 0, -21)
	return time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.Local).UnixMilli()
}

func secondsToMillis(v int64) int64 {
	switch {
	case v <= 0:
		return 0
	case v > 100_000_000_000:
		return v
	default:
		return v * 1000
	}
}

func plainText(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	s := htmlTagRe.ReplaceAllString(raw, " ")
	s = html.UnescapeString(strings.ReplaceAll(s, "&nbsp;", " "))
	return strings.TrimSpace(htmlSpaceRe.ReplaceAllString(s, " "))
}

func limitCourses(in []domain.MoodleCourse, n int) []domain.MoodleCourse {
	if len(in) <= n {
		return in
	}
	return in[:n]
}

func decodeObj(raw json.RawMessage) map[string]any {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	return m
}

func decodeArr(raw json.RawMessage) []any {
	var a []any
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil
	}
	return a
}

func mObj(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	v, _ := m[key].(map[string]any)
	return v
}

func mArr(m map[string]any, key string) []any {
	if m == nil {
		return nil
	}
	v, _ := m[key].([]any)
	return v
}

func mText(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, k := range keys {
		raw, ok := m[k]
		if !ok || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				return s
			}
		case float64:
			return strconv.FormatInt(int64(v), 10)
		case bool:
			if v {
				return "true"
			}
			return "false"
		}
	}
	return ""
}

func mLong(m map[string]any, keys ...string) int64 {
	if m == nil {
		return 0
	}
	for _, k := range keys {
		raw, ok := m[k]
		if !ok || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case float64:
			return int64(v)
		case string:
			if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
				return n
			}
		}
	}
	return 0
}
