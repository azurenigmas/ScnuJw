package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/jwxt"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
	"github.com/egoist/mygo/plugins/sqlite"
)

var _ plugin.KVStore = (*Store)(nil)

// Store wraps MyGo's zero-cgo SQLite database for ScnuJw local persistence and plugin KV/audit storage.
type Store struct {
	db *sqlite.DB
}

// Open opens (or creates) the SQLite database at path with WAL enabled and BusyTimeout = 5s.
func Open(ctx context.Context, path string) (*Store, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("store: mkdir: %w", err)
		}
	}
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{
		BusyTimeout: 5 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("store: open sqlite: %w", err)
	}
	s := &Store{db: db}
	if err := s.init(ctx, path == ":memory:"); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close truncates the WAL journal (bounded to 2s) and closes the underlying database connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _ = s.db.Query(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	return s.db.Close()
}

// DB exposes the underlying *sqlite.DB for advanced callers.
func (s *Store) DB() *sqlite.DB {
	return s.db
}

func (s *Store) init(ctx context.Context, inMemory bool) error {
	if !inMemory {
		// PRAGMA journal_mode returns a result row, so run with Query.
		if _, err := s.db.Query(ctx, "PRAGMA journal_mode=WAL"); err != nil {
			return fmt.Errorf("store: enable WAL: %w", err)
		}
	}
	if _, err := s.db.Query(ctx, "PRAGMA synchronous=NORMAL"); err != nil {
		return fmt.Errorf("store: set synchronous: %w", err)
	}

	stmts := make([]sqlite.Statement, 0, len(schemaDDL))
	for _, ddl := range schemaDDL {
		stmts = append(stmts, sqlite.Statement{SQL: ddl})
	}
	if _, err := s.db.Transaction(ctx, stmts); err != nil {
		return fmt.Errorf("store: migrate schema: %w", err)
	}
	return nil
}

var schemaDDL = []string{
	`CREATE TABLE IF NOT EXISTS courses (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		code TEXT NOT NULL,
		day_of_week INTEGER NOT NULL,
		start_section INTEGER NOT NULL,
		end_section INTEGER NOT NULL,
		week_mask INTEGER NOT NULL,
		weeks_text TEXT NOT NULL,
		room TEXT NOT NULL,
		campus TEXT NOT NULL,
		teacher TEXT NOT NULL,
		credit TEXT NOT NULL,
		category TEXT NOT NULL,
		exam_mode TEXT NOT NULL,
		class_name TEXT NOT NULL,
		xnm TEXT NOT NULL,
		xqm TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_courses_term ON courses(xnm, xqm)`,

	`CREATE TABLE IF NOT EXISTS grades (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		code TEXT NOT NULL,
		score TEXT NOT NULL,
		score_value REAL NOT NULL,
		gpa REAL NOT NULL,
		credit REAL NOT NULL,
		course_type TEXT NOT NULL,
		exam_mode TEXT NOT NULL,
		xnm TEXT NOT NULL,
		xqm TEXT NOT NULL,
		jxb_id TEXT NOT NULL,
		xh_id TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_grades_term ON grades(xnm, xqm)`,

	`CREATE TABLE IF NOT EXISTS exams (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		time_text TEXT NOT NULL,
		timestamp INTEGER NOT NULL,
		location TEXT NOT NULL,
		seat TEXT NOT NULL,
		exam_type TEXT NOT NULL,
		xnm TEXT NOT NULL,
		xqm TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_exams_term ON exams(xnm, xqm)`,

	`CREATE TABLE IF NOT EXISTS moodle_courses (
		id INTEGER PRIMARY KEY,
		full_name TEXT NOT NULL,
		short_name TEXT NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS moodle_assignments (
		id TEXT PRIMARY KEY,
		course_id INTEGER NOT NULL,
		course_name TEXT NOT NULL,
		name TEXT NOT NULL,
		intro TEXT NOT NULL,
		due_date INTEGER NOT NULL,
		submitted INTEGER NOT NULL,
		graded INTEGER NOT NULL,
		grade_text TEXT NOT NULL,
		attachments_json TEXT NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS moodle_announcements (
		id TEXT PRIMARY KEY,
		course_id INTEGER NOT NULL,
		course_name TEXT NOT NULL,
		subject TEXT NOT NULL,
		author TEXT NOT NULL,
		created INTEGER NOT NULL,
		message TEXT NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS moodle_quizzes (
		id TEXT PRIMARY KEY,
		course_id INTEGER NOT NULL,
		course_name TEXT NOT NULL,
		name TEXT NOT NULL,
		open_date INTEGER NOT NULL,
		close_date INTEGER NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS moodle_files (
		id TEXT PRIMARY KEY,
		course_id INTEGER NOT NULL,
		course_name TEXT NOT NULL,
		section TEXT NOT NULL,
		file_name TEXT NOT NULL,
		file_url TEXT NOT NULL,
		size INTEGER NOT NULL,
		mime_type TEXT NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS academic_overview (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		gpa TEXT NOT NULL,
		planned_count INTEGER NOT NULL,
		passed_count INTEGER NOT NULL,
		failed_count INTEGER NOT NULL,
		not_taken_count INTEGER NOT NULL,
		in_progress_count INTEGER NOT NULL,
		extra_passed_count INTEGER NOT NULL,
		extra_failed_count INTEGER NOT NULL,
		stat_time TEXT NOT NULL,
		required_credits REAL NOT NULL,
		earned_credits REAL NOT NULL,
		fetched_at INTEGER NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS curriculum_nodes (
		id TEXT PRIMARY KEY,
		parent_id TEXT NOT NULL,
		depth INTEGER NOT NULL,
		sort_index INTEGER NOT NULL,
		name TEXT NOT NULL,
		required_credits REAL NOT NULL,
		earned_credits REAL NOT NULL,
		missing_credits REAL NOT NULL,
		logic TEXT NOT NULL,
		satisfied INTEGER NOT NULL,
		course_total INTEGER NOT NULL,
		course_passed INTEGER NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS curriculum_courses (
		id TEXT PRIMARY KEY,
		node_id TEXT NOT NULL,
		sort_index INTEGER NOT NULL,
		status TEXT NOT NULL,
		term_text TEXT NOT NULL,
		code TEXT NOT NULL,
		name TEXT NOT NULL,
		credit TEXT NOT NULL,
		best_score TEXT NOT NULL,
		gpa TEXT NOT NULL,
		suggested_term TEXT NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS second_class_grades (
		id TEXT PRIMARY KEY,
		xnm TEXT NOT NULL,
		xqm TEXT NOT NULL,
		term_text TEXT NOT NULL,
		code TEXT NOT NULL,
		name TEXT NOT NULL,
		class_name TEXT NOT NULL,
		teacher TEXT NOT NULL,
		college TEXT NOT NULL,
		hours TEXT NOT NULL,
		score TEXT NOT NULL,
		remark TEXT NOT NULL,
		category TEXT NOT NULL,
		belonging TEXT NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS jwxt_messages (
		id TEXT PRIMARY KEY,
		title TEXT NOT NULL,
		content TEXT NOT NULL,
		role TEXT NOT NULL,
		created_at TEXT NOT NULL,
		read INTEGER NOT NULL,
		seen_at INTEGER NOT NULL DEFAULT 0
	)`,

	`CREATE TABLE IF NOT EXISTS filtered_courses (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		code TEXT NOT NULL,
		teacher TEXT NOT NULL,
		class_name TEXT NOT NULL,
		time TEXT NOT NULL,
		place TEXT NOT NULL,
		mode TEXT NOT NULL,
		selected_at TEXT NOT NULL,
		seen_at INTEGER NOT NULL DEFAULT 0
	)`,

	`CREATE TABLE IF NOT EXISTS textbooks (
		id TEXT PRIMARY KEY,
		xnm TEXT NOT NULL,
		xqm TEXT NOT NULL,
		course_name TEXT NOT NULL,
		course_code TEXT NOT NULL,
		class_name TEXT NOT NULL,
		teacher TEXT NOT NULL,
		book_name TEXT NOT NULL,
		author TEXT NOT NULL,
		publisher TEXT NOT NULL,
		edition TEXT NOT NULL,
		isbn TEXT NOT NULL,
		publish_date TEXT NOT NULL,
		price TEXT NOT NULL,
		category TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_textbooks_term ON textbooks(xnm, xqm)`,

	`CREATE TABLE IF NOT EXISTS notified_events (
		event_key TEXT PRIMARY KEY,
		kind TEXT NOT NULL,
		notified_at INTEGER NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,

	`CREATE TABLE IF NOT EXISTS plugin_kv (
		plugin_id TEXT NOT NULL,
		key TEXT NOT NULL,
		value TEXT NOT NULL,
		updated_at INTEGER NOT NULL,
		PRIMARY KEY (plugin_id, key)
	)`,

	`CREATE TABLE IF NOT EXISTS mcp_audit (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		plugin_id TEXT NOT NULL,
		tool TEXT NOT NULL,
		args_digest TEXT NOT NULL,
		result_code TEXT NOT NULL,
		source TEXT NOT NULL,
		duration_ms INTEGER NOT NULL,
		nonce TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS idx_mcp_audit_plugin_time ON mcp_audit(plugin_id, id DESC)`,
}

// ---------------------------------------------------------------- Courses

func (s *Store) ReplaceCourses(ctx context.Context, xnm, xqm string, courses []domain.Course) error {
	stmts := make([]sqlite.Statement, 0, len(courses)+1)
	stmts = append(stmts, sqlite.Statement{
		SQL:  "DELETE FROM courses WHERE xnm = ? AND xqm = ?",
		Args: []any{xnm, xqm},
	})
	for _, c := range courses {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT OR REPLACE INTO courses(
				id,name,code,day_of_week,start_section,end_section,week_mask,weeks_text,
				room,campus,teacher,credit,category,exam_mode,class_name,xnm,xqm
			) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			Args: []any{
				c.ID, c.Name, c.Code, c.DayOfWeek, c.StartSection, c.EndSection, c.WeekMask, c.WeeksText,
				c.Room, c.Campus, c.Teacher, c.Credit, c.Category, c.ExamMode, c.ClassName, c.XNM, c.XQM,
			},
		})
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

func (s *Store) ListCourses(ctx context.Context, xnm, xqm string) ([]domain.Course, error) {
	rows, err := s.db.Query(ctx, `SELECT id,name,code,day_of_week,start_section,end_section,week_mask,weeks_text,
		room,campus,teacher,credit,category,exam_mode,class_name,xnm,xqm
		FROM courses WHERE xnm = ? AND xqm = ? ORDER BY day_of_week, start_section, name`, xnm, xqm)
	if err != nil {
		return nil, err
	}
	return scanCourses(rows), nil
}

func (s *Store) ListAllCourses(ctx context.Context) ([]domain.Course, error) {
	rows, err := s.db.Query(ctx, `SELECT id,name,code,day_of_week,start_section,end_section,week_mask,weeks_text,
		room,campus,teacher,credit,category,exam_mode,class_name,xnm,xqm
		FROM courses ORDER BY xnm DESC, xqm DESC, day_of_week, start_section`)
	if err != nil {
		return nil, err
	}
	return scanCourses(rows), nil
}

// HasCourses reports whether at least one course is cached for the given term.
func (s *Store) HasCourses(ctx context.Context, xnm, xqm string) (bool, error) {
	rows, err := s.db.Query(ctx, "SELECT 1 FROM courses WHERE xnm = ? AND xqm = ? LIMIT 1", xnm, xqm)
	if err != nil {
		return false, err
	}
	return len(rows.Values) > 0, nil
}

func scanCourses(rows sqlite.Rows) []domain.Course {
	out := make([]domain.Course, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, domain.Course{
			ID:           colStr(r, 0),
			Name:         colStr(r, 1),
			Code:         colStr(r, 2),
			DayOfWeek:    colInt(r, 3),
			StartSection: colInt(r, 4),
			EndSection:   colInt(r, 5),
			WeekMask:     colInt(r, 6),
			WeeksText:    colStr(r, 7),
			Room:         colStr(r, 8),
			Campus:       colStr(r, 9),
			Teacher:      colStr(r, 10),
			Credit:       colStr(r, 11),
			Category:     colStr(r, 12),
			ExamMode:     colStr(r, 13),
			ClassName:    colStr(r, 14),
			XNM:          colStr(r, 15),
			XQM:          colStr(r, 16),
		})
	}
	return out
}

// ---------------------------------------------------------------- Grades

func (s *Store) ReplaceGrades(ctx context.Context, xnm, xqm string, grades []domain.Grade) error {
	stmts := make([]sqlite.Statement, 0, len(grades)+1)
	stmts = append(stmts, sqlite.Statement{
		SQL:  "DELETE FROM grades WHERE xnm = ? AND xqm = ?",
		Args: []any{xnm, xqm},
	})
	for _, g := range grades {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT OR REPLACE INTO grades(
				id,name,code,score,score_value,gpa,credit,course_type,exam_mode,xnm,xqm,jxb_id,xh_id
			) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			Args: []any{
				g.ID, g.Name, g.Code, g.Score, g.ScoreValue, g.GPA, g.Credit,
				g.CourseType, g.ExamMode, g.XNM, g.XQM, g.JxbID, g.XhID,
			},
		})
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

func (s *Store) ListGrades(ctx context.Context, xnm, xqm string) ([]domain.Grade, error) {
	rows, err := s.db.Query(ctx, `SELECT id,name,code,score,score_value,gpa,credit,course_type,exam_mode,xnm,xqm,jxb_id,xh_id
		FROM grades WHERE xnm = ? AND xqm = ? ORDER BY name`, xnm, xqm)
	if err != nil {
		return nil, err
	}
	return scanGrades(rows), nil
}

func (s *Store) ListAllGrades(ctx context.Context) ([]domain.Grade, error) {
	rows, err := s.db.Query(ctx, `SELECT id,name,code,score,score_value,gpa,credit,course_type,exam_mode,xnm,xqm,jxb_id,xh_id
		FROM grades ORDER BY xnm DESC, xqm DESC, name`)
	if err != nil {
		return nil, err
	}
	return scanGrades(rows), nil
}

func (s *Store) GradeIDs(ctx context.Context, xnm, xqm string) ([]string, error) {
	return s.queryIDs(ctx, "SELECT id FROM grades WHERE xnm = ? AND xqm = ?", xnm, xqm)
}

// GradeScoreMap returns a map of grade ID -> score string for the given term.
func (s *Store) GradeScoreMap(ctx context.Context, xnm, xqm string) (map[string]string, error) {
	rows, err := s.db.Query(ctx, "SELECT id, score FROM grades WHERE xnm = ? AND xqm = ?", xnm, xqm)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows.Values))
	for _, r := range rows.Values {
		if id := colStr(r, 0); id != "" {
			out[id] = colStr(r, 1)
		}
	}
	return out, nil
}

func scanGrades(rows sqlite.Rows) []domain.Grade {
	out := make([]domain.Grade, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, domain.Grade{
			ID:         colStr(r, 0),
			Name:       colStr(r, 1),
			Code:       colStr(r, 2),
			Score:      colStr(r, 3),
			ScoreValue: colFloat(r, 4),
			GPA:        colFloat(r, 5),
			Credit:     colFloat(r, 6),
			CourseType: colStr(r, 7),
			ExamMode:   colStr(r, 8),
			XNM:        colStr(r, 9),
			XQM:        colStr(r, 10),
			JxbID:      colStr(r, 11),
			XhID:       colStr(r, 12),
		})
	}
	return out
}

// ---------------------------------------------------------------- Exams

func (s *Store) ReplaceExams(ctx context.Context, xnm, xqm string, exams []domain.Exam) error {
	stmts := make([]sqlite.Statement, 0, len(exams)+1)
	stmts = append(stmts, sqlite.Statement{
		SQL:  "DELETE FROM exams WHERE xnm = ? AND xqm = ?",
		Args: []any{xnm, xqm},
	})
	for _, e := range exams {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT OR REPLACE INTO exams(
				id,name,time_text,timestamp,location,seat,exam_type,xnm,xqm
			) VALUES (?,?,?,?,?,?,?,?,?)`,
			Args: []any{e.ID, e.Name, e.TimeText, e.Timestamp, e.Location, e.Seat, e.ExamType, e.XNM, e.XQM},
		})
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

func (s *Store) ListExams(ctx context.Context, xnm, xqm string) ([]domain.Exam, error) {
	rows, err := s.db.Query(ctx, `SELECT id,name,time_text,timestamp,location,seat,exam_type,xnm,xqm
		FROM exams WHERE xnm = ? AND xqm = ? ORDER BY CASE WHEN timestamp > 0 THEN 0 ELSE 1 END, timestamp ASC, name`, xnm, xqm)
	if err != nil {
		return nil, err
	}
	return scanExams(rows), nil
}

func (s *Store) ListAllExams(ctx context.Context) ([]domain.Exam, error) {
	rows, err := s.db.Query(ctx, `SELECT id,name,time_text,timestamp,location,seat,exam_type,xnm,xqm
		FROM exams ORDER BY xnm DESC, xqm DESC, CASE WHEN timestamp > 0 THEN 0 ELSE 1 END, timestamp ASC`)
	if err != nil {
		return nil, err
	}
	return scanExams(rows), nil
}

func (s *Store) ExamIDs(ctx context.Context, xnm, xqm string) ([]string, error) {
	return s.queryIDs(ctx, "SELECT id FROM exams WHERE xnm = ? AND xqm = ?", xnm, xqm)
}

func scanExams(rows sqlite.Rows) []domain.Exam {
	out := make([]domain.Exam, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, domain.Exam{
			ID:        colStr(r, 0),
			Name:      colStr(r, 1),
			TimeText:  colStr(r, 2),
			Timestamp: colInt64(r, 3),
			Location:  colStr(r, 4),
			Seat:      colStr(r, 5),
			ExamType:  colStr(r, 6),
			XNM:       colStr(r, 7),
			XQM:       colStr(r, 8),
		})
	}
	return out
}

// ---------------------------------------------------------------- Moodle

func (s *Store) ReplaceMoodleAll(
	ctx context.Context,
	courses []domain.MoodleCourse,
	assignments []domain.Assignment,
	announcements []domain.Announcement,
	quizzes []domain.Quiz,
	files []domain.MoodleFile,
) error {
	stmts := make([]sqlite.Statement, 0, 5+len(courses)+len(assignments)+len(announcements)+len(quizzes)+len(files))
	stmts = append(stmts,
		sqlite.Statement{SQL: "DELETE FROM moodle_courses"},
		sqlite.Statement{SQL: "DELETE FROM moodle_assignments"},
		sqlite.Statement{SQL: "DELETE FROM moodle_announcements"},
		sqlite.Statement{SQL: "DELETE FROM moodle_quizzes"},
		sqlite.Statement{SQL: "DELETE FROM moodle_files"},
	)
	for _, c := range courses {
		stmts = append(stmts, sqlite.Statement{
			SQL:  "INSERT OR REPLACE INTO moodle_courses(id,full_name,short_name) VALUES (?,?,?)",
			Args: []any{c.ID, c.FullName, c.ShortName},
		})
	}
	for _, a := range assignments {
		attJSON := a.AttachmentsJSON
		if attJSON == "" && len(a.Attachments) > 0 {
			if b, err := json.Marshal(a.Attachments); err == nil {
				attJSON = string(b)
			}
		}
		if attJSON == "" {
			attJSON = "[]"
		}
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT OR REPLACE INTO moodle_assignments(
				id,course_id,course_name,name,intro,due_date,submitted,graded,grade_text,attachments_json
			) VALUES (?,?,?,?,?,?,?,?,?,?)`,
			Args: []any{a.ID, a.CourseID, a.CourseName, a.Name, a.Intro, a.DueDate, a.Submitted, a.Graded, a.GradeText, attJSON},
		})
	}
	for _, ann := range announcements {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT OR REPLACE INTO moodle_announcements(
				id,course_id,course_name,subject,author,created,message
			) VALUES (?,?,?,?,?,?,?)`,
			Args: []any{ann.ID, ann.CourseID, ann.CourseName, ann.Subject, ann.Author, ann.Created, ann.Message},
		})
	}
	for _, q := range quizzes {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT OR REPLACE INTO moodle_quizzes(
				id,course_id,course_name,name,open_date,close_date
			) VALUES (?,?,?,?,?,?)`,
			Args: []any{q.ID, q.CourseID, q.CourseName, q.Name, q.OpenDate, q.CloseDate},
		})
	}
	for _, f := range files {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT OR REPLACE INTO moodle_files(
				id,course_id,course_name,section,file_name,file_url,size,mime_type
			) VALUES (?,?,?,?,?,?,?,?)`,
			Args: []any{f.ID, f.CourseID, f.CourseName, f.Section, f.FileName, f.FileURL, f.Size, f.MimeType},
		})
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

func (s *Store) ListMoodleCourses(ctx context.Context) ([]domain.MoodleCourse, error) {
	rows, err := s.db.Query(ctx, "SELECT id,full_name,short_name FROM moodle_courses ORDER BY full_name")
	if err != nil {
		return nil, err
	}
	out := make([]domain.MoodleCourse, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, domain.MoodleCourse{ID: colInt64(r, 0), FullName: colStr(r, 1), ShortName: colStr(r, 2)})
	}
	return out, nil
}

func (s *Store) ListAssignments(ctx context.Context) ([]domain.Assignment, error) {
	rows, err := s.db.Query(ctx, `SELECT id,course_id,course_name,name,intro,due_date,submitted,graded,grade_text,attachments_json
		FROM moodle_assignments ORDER BY CASE WHEN due_date > 0 THEN 0 ELSE 1 END, due_date ASC, name`)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Assignment, 0, len(rows.Values))
	for _, r := range rows.Values {
		attJSON := colStr(r, 9)
		var atts []domain.AssignmentAttachment
		if attJSON != "" && attJSON != "[]" {
			_ = json.Unmarshal([]byte(attJSON), &atts)
		}
		out = append(out, domain.Assignment{
			ID:              colStr(r, 0),
			CourseID:        colInt64(r, 1),
			CourseName:      colStr(r, 2),
			Name:            colStr(r, 3),
			Intro:           colStr(r, 4),
			DueDate:         colInt64(r, 5),
			Submitted:       colBool(r, 6),
			Graded:          colBool(r, 7),
			GradeText:       colStr(r, 8),
			AttachmentsJSON: attJSON,
			Attachments:     atts,
		})
	}
	return out, nil
}

func (s *Store) ListAnnouncements(ctx context.Context) ([]domain.Announcement, error) {
	rows, err := s.db.Query(ctx, `SELECT id,course_id,course_name,subject,author,created,message
		FROM moodle_announcements ORDER BY created DESC`)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Announcement, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, domain.Announcement{
			ID:         colStr(r, 0),
			CourseID:   colInt64(r, 1),
			CourseName: colStr(r, 2),
			Subject:    colStr(r, 3),
			Author:     colStr(r, 4),
			Created:    colInt64(r, 5),
			Message:    colStr(r, 6),
		})
	}
	return out, nil
}

func (s *Store) ListQuizzes(ctx context.Context) ([]domain.Quiz, error) {
	rows, err := s.db.Query(ctx, `SELECT id,course_id,course_name,name,open_date,close_date
		FROM moodle_quizzes ORDER BY CASE WHEN close_date > 0 THEN 0 ELSE 1 END, close_date ASC, name`)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Quiz, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, domain.Quiz{
			ID:         colStr(r, 0),
			CourseID:   colInt64(r, 1),
			CourseName: colStr(r, 2),
			Name:       colStr(r, 3),
			OpenDate:   colInt64(r, 4),
			CloseDate:  colInt64(r, 5),
		})
	}
	return out, nil
}

func (s *Store) ListMoodleFiles(ctx context.Context) ([]domain.MoodleFile, error) {
	rows, err := s.db.Query(ctx, `SELECT id,course_id,course_name,section,file_name,file_url,size,mime_type
		FROM moodle_files ORDER BY course_name, section, file_name`)
	if err != nil {
		return nil, err
	}
	out := make([]domain.MoodleFile, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, domain.MoodleFile{
			ID:         colStr(r, 0),
			CourseID:   colInt64(r, 1),
			CourseName: colStr(r, 2),
			Section:    colStr(r, 3),
			FileName:   colStr(r, 4),
			FileURL:    colStr(r, 5),
			Size:       colInt64(r, 6),
			MimeType:   colStr(r, 7),
		})
	}
	return out, nil
}

func (s *Store) AssignmentIDs(ctx context.Context) ([]string, error) {
	return s.queryIDs(ctx, "SELECT id FROM moodle_assignments")
}

func (s *Store) AnnouncementIDs(ctx context.Context) ([]string, error) {
	return s.queryIDs(ctx, "SELECT id FROM moodle_announcements")
}

// ---------------------------------------------------------------- Academic Overview & Curriculum

func (s *Store) SaveAcademic(
	ctx context.Context,
	overview domain.AcademicOverview,
	nodes []domain.CurriculumNode,
	courses []domain.CurriculumCourse,
	replaceTree bool,
) error {
	stmts := []sqlite.Statement{
		{
			SQL: `INSERT OR REPLACE INTO academic_overview(
				id,gpa,planned_count,passed_count,failed_count,not_taken_count,in_progress_count,
				extra_passed_count,extra_failed_count,stat_time,required_credits,earned_credits,fetched_at
			) VALUES (1,?,?,?,?,?,?,?,?,?,?,?,?)`,
			Args: []any{
				overview.GPA, overview.PlannedCount, overview.PassedCount, overview.FailedCount,
				overview.NotTakenCount, overview.InProgressCount, overview.ExtraPassedCount,
				overview.ExtraFailedCount, overview.StatTime, overview.RequiredCredits,
				overview.EarnedCredits, overview.FetchedAt,
			},
		},
	}
	if replaceTree {
		stmts = append(stmts,
			sqlite.Statement{SQL: "DELETE FROM curriculum_nodes"},
			sqlite.Statement{SQL: "DELETE FROM curriculum_courses"},
		)
		for _, n := range nodes {
			stmts = append(stmts, sqlite.Statement{
				SQL: `INSERT OR REPLACE INTO curriculum_nodes(
					id,parent_id,depth,sort_index,name,required_credits,earned_credits,
					missing_credits,logic,satisfied,course_total,course_passed
				) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
				Args: []any{
					n.ID, n.ParentID, n.Depth, n.SortIndex, n.Name, n.RequiredCredits,
					n.EarnedCredits, n.MissingCredits, n.Logic, n.Satisfied, n.CourseTotal, n.CoursePassed,
				},
			})
		}
		for _, c := range courses {
			stmts = append(stmts, sqlite.Statement{
				SQL: `INSERT OR REPLACE INTO curriculum_courses(
					id,node_id,sort_index,status,term_text,code,name,credit,best_score,gpa,suggested_term
				) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
				Args: []any{
					c.ID, c.NodeID, c.SortIndex, c.Status, c.TermText, c.Code,
					c.Name, c.Credit, c.BestScore, c.GPA, c.SuggestedTerm,
				},
			})
		}
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

func (s *Store) LoadAcademic(ctx context.Context) (*domain.AcademicOverview, []domain.CurriculumNode, []domain.CurriculumCourse, error) {
	ovRows, err := s.db.Query(ctx, `SELECT gpa,planned_count,passed_count,failed_count,not_taken_count,in_progress_count,
		extra_passed_count,extra_failed_count,stat_time,required_credits,earned_credits,fetched_at
		FROM academic_overview WHERE id = 1`)
	if err != nil {
		return nil, nil, nil, err
	}
	var ov *domain.AcademicOverview
	if len(ovRows.Values) > 0 {
		r := ovRows.Values[0]
		ov = &domain.AcademicOverview{
			GPA:              colStr(r, 0),
			PlannedCount:     colInt(r, 1),
			PassedCount:      colInt(r, 2),
			FailedCount:      colInt(r, 3),
			NotTakenCount:    colInt(r, 4),
			InProgressCount:  colInt(r, 5),
			ExtraPassedCount: colInt(r, 6),
			ExtraFailedCount: colInt(r, 7),
			StatTime:         colStr(r, 8),
			RequiredCredits:  colFloat(r, 9),
			EarnedCredits:    colFloat(r, 10),
			FetchedAt:        colInt64(r, 11),
		}
	}

	nRows, err := s.db.Query(ctx, `SELECT id,parent_id,depth,sort_index,name,required_credits,earned_credits,
		missing_credits,logic,satisfied,course_total,course_passed
		FROM curriculum_nodes ORDER BY sort_index`)
	if err != nil {
		return nil, nil, nil, err
	}
	nodes := make([]domain.CurriculumNode, 0, len(nRows.Values))
	for _, r := range nRows.Values {
		nodes = append(nodes, domain.CurriculumNode{
			ID:              colStr(r, 0),
			ParentID:        colStr(r, 1),
			Depth:           colInt(r, 2),
			SortIndex:       colInt(r, 3),
			Name:            colStr(r, 4),
			RequiredCredits: colFloat(r, 5),
			EarnedCredits:   colFloat(r, 6),
			MissingCredits:  colFloat(r, 7),
			Logic:           colStr(r, 8),
			Satisfied:       colBool(r, 9),
			CourseTotal:     colInt(r, 10),
			CoursePassed:    colInt(r, 11),
		})
	}

	cRows, err := s.db.Query(ctx, `SELECT id,node_id,sort_index,status,term_text,code,name,credit,best_score,gpa,suggested_term
		FROM curriculum_courses ORDER BY node_id, sort_index`)
	if err != nil {
		return nil, nil, nil, err
	}
	courses := make([]domain.CurriculumCourse, 0, len(cRows.Values))
	for _, r := range cRows.Values {
		courses = append(courses, domain.CurriculumCourse{
			ID:            colStr(r, 0),
			NodeID:        colStr(r, 1),
			SortIndex:     colInt(r, 2),
			Status:        colStr(r, 3),
			TermText:      colStr(r, 4),
			Code:          colStr(r, 5),
			Name:          colStr(r, 6),
			Credit:        colStr(r, 7),
			BestScore:     colStr(r, 8),
			GPA:           colStr(r, 9),
			SuggestedTerm: colStr(r, 10),
		})
	}
	return ov, nodes, courses, nil
}

// ---------------------------------------------------------------- Second Class Grades

func (s *Store) ReplaceSecondClassGrades(ctx context.Context, items []domain.SecondClassGrade) error {
	stmts := make([]sqlite.Statement, 0, len(items)+1)
	stmts = append(stmts, sqlite.Statement{SQL: "DELETE FROM second_class_grades"})
	for _, g := range items {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT OR REPLACE INTO second_class_grades(
				id,xnm,xqm,term_text,code,name,class_name,teacher,college,hours,score,remark,category,belonging
			) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			Args: []any{
				g.ID, g.XNM, g.XQM, g.TermText, g.Code, g.Name, g.ClassName,
				g.Teacher, g.College, g.Hours, g.Score, g.Remark, g.Category, g.Belonging,
			},
		})
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

func (s *Store) ListSecondClassGrades(ctx context.Context) ([]domain.SecondClassGrade, error) {
	rows, err := s.db.Query(ctx, `SELECT id,xnm,xqm,term_text,code,name,class_name,teacher,college,hours,score,remark,category,belonging
		FROM second_class_grades ORDER BY xnm DESC, xqm DESC, name`)
	if err != nil {
		return nil, err
	}
	out := make([]domain.SecondClassGrade, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, domain.SecondClassGrade{
			ID:        colStr(r, 0),
			XNM:       colStr(r, 1),
			XQM:       colStr(r, 2),
			TermText:  colStr(r, 3),
			Code:      colStr(r, 4),
			Name:      colStr(r, 5),
			ClassName: colStr(r, 6),
			Teacher:   colStr(r, 7),
			College:   colStr(r, 8),
			Hours:     colStr(r, 9),
			Score:     colStr(r, 10),
			Remark:    colStr(r, 11),
			Category:  colStr(r, 12),
			Belonging: colStr(r, 13),
		})
	}
	return out, nil
}

// ---------------------------------------------------------------- JWXT Messages

func (s *Store) UpsertMessages(ctx context.Context, unread []domain.JwxtMessage, read []domain.JwxtMessage, replaceRead bool) error {
	return s.db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		seenRows, err := tx.Query("SELECT id, seen_at FROM jwxt_messages")
		if err != nil {
			return err
		}
		seenMap := make(map[string]int64, len(seenRows.Values))
		for _, r := range seenRows.Values {
			seenMap[colStr(r, 0)] = colInt64(r, 1)
		}

		if _, err := tx.Execute("DELETE FROM jwxt_messages WHERE read = 0"); err != nil {
			return err
		}
		if replaceRead {
			if _, err := tx.Execute("DELETE FROM jwxt_messages WHERE read = 1"); err != nil {
				return err
			}
		}
		insert := func(m domain.JwxtMessage) error {
			seenAt := m.SeenAt
			if seenAt == 0 {
				seenAt = seenMap[m.ID]
			}
			_, err := tx.Execute(`INSERT OR REPLACE INTO jwxt_messages(
				id,title,content,role,created_at,read,seen_at
			) VALUES (?,?,?,?,?,?,?)`, m.ID, m.Title, m.Content, m.Role, m.CreatedAt, m.Read, seenAt)
			return err
		}
		for _, m := range unread {
			if err := insert(m); err != nil {
				return err
			}
		}
		if replaceRead {
			for _, m := range read {
				if err := insert(m); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *Store) ListMessages(ctx context.Context) ([]domain.JwxtMessage, error) {
	rows, err := s.db.Query(ctx, `SELECT id,title,content,role,created_at,read,seen_at
		FROM jwxt_messages ORDER BY read ASC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	out := make([]domain.JwxtMessage, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, domain.JwxtMessage{
			ID:        colStr(r, 0),
			Title:     colStr(r, 1),
			Content:   colStr(r, 2),
			Role:      colStr(r, 3),
			CreatedAt: colStr(r, 4),
			Read:      colBool(r, 5),
			SeenAt:    colInt64(r, 6),
		})
	}
	return out, nil
}

func (s *Store) MessageIDs(ctx context.Context) ([]string, error) {
	return s.queryIDs(ctx, "SELECT id FROM jwxt_messages")
}

func (s *Store) MarkMessageSeen(ctx context.Context, id string, seenAt int64) error {
	_, err := s.db.Execute(ctx, "UPDATE jwxt_messages SET seen_at = ? WHERE id = ?", seenAt, id)
	return err
}

// ---------------------------------------------------------------- Filtered Courses

func (s *Store) ReplaceFilteredCourses(ctx context.Context, items []domain.FilteredCourse) error {
	return s.db.TransactionFunc(ctx, func(tx *sqlite.Tx) error {
		seenRows, err := tx.Query("SELECT id, seen_at FROM filtered_courses")
		if err != nil {
			return err
		}
		seenMap := make(map[string]int64, len(seenRows.Values))
		for _, r := range seenRows.Values {
			seenMap[colStr(r, 0)] = colInt64(r, 1)
		}
		if _, err := tx.Execute("DELETE FROM filtered_courses"); err != nil {
			return err
		}
		for _, f := range items {
			seenAt := f.SeenAt
			if seenAt == 0 {
				seenAt = seenMap[f.ID]
			}
			if _, err := tx.Execute(`INSERT OR REPLACE INTO filtered_courses(
				id,name,code,teacher,class_name,time,place,mode,selected_at,seen_at
			) VALUES (?,?,?,?,?,?,?,?,?,?)`,
				f.ID, f.Name, f.Code, f.Teacher, f.ClassName, f.Time, f.Place, f.Mode, f.SelectedAt, seenAt); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) ListFilteredCourses(ctx context.Context) ([]domain.FilteredCourse, error) {
	rows, err := s.db.Query(ctx, `SELECT id,name,code,teacher,class_name,time,place,mode,selected_at,seen_at
		FROM filtered_courses ORDER BY selected_at DESC, name`)
	if err != nil {
		return nil, err
	}
	out := make([]domain.FilteredCourse, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, domain.FilteredCourse{
			ID:         colStr(r, 0),
			Name:       colStr(r, 1),
			Code:       colStr(r, 2),
			Teacher:    colStr(r, 3),
			ClassName:  colStr(r, 4),
			Time:       colStr(r, 5),
			Place:      colStr(r, 6),
			Mode:       colStr(r, 7),
			SelectedAt: colStr(r, 8),
			SeenAt:     colInt64(r, 9),
		})
	}
	return out, nil
}

func (s *Store) MarkFilteredSeen(ctx context.Context, id string, seenAt int64) error {
	_, err := s.db.Execute(ctx, "UPDATE filtered_courses SET seen_at = ? WHERE id = ?", seenAt, id)
	return err
}

// ---------------------------------------------------------------- Textbooks

func (s *Store) ReplaceTextbooks(ctx context.Context, xnm, xqm string, items []domain.Textbook) error {
	stmts := make([]sqlite.Statement, 0, len(items)+1)
	stmts = append(stmts, sqlite.Statement{
		SQL:  "DELETE FROM textbooks WHERE xnm = ? AND xqm = ?",
		Args: []any{xnm, xqm},
	})
	for _, b := range items {
		stmts = append(stmts, sqlite.Statement{
			SQL: `INSERT OR REPLACE INTO textbooks(
				id,xnm,xqm,course_name,course_code,class_name,teacher,book_name,author,
				publisher,edition,isbn,publish_date,price,category
			) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			Args: []any{
				b.ID, b.XNM, b.XQM, b.CourseName, b.CourseCode, b.ClassName, b.Teacher,
				b.BookName, b.Author, b.Publisher, b.Edition, b.ISBN, b.PublishDate, b.Price, b.Category,
			},
		})
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

func (s *Store) ListTextbooks(ctx context.Context, xnm, xqm string) ([]domain.Textbook, error) {
	rows, err := s.db.Query(ctx, `SELECT id,xnm,xqm,course_name,course_code,class_name,teacher,book_name,author,
		publisher,edition,isbn,publish_date,price,category
		FROM textbooks WHERE xnm = ? AND xqm = ? ORDER BY course_name, book_name`, xnm, xqm)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Textbook, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, domain.Textbook{
			ID:          colStr(r, 0),
			XNM:         colStr(r, 1),
			XQM:         colStr(r, 2),
			CourseName:  colStr(r, 3),
			CourseCode:  colStr(r, 4),
			ClassName:   colStr(r, 5),
			Teacher:     colStr(r, 6),
			BookName:    colStr(r, 7),
			Author:      colStr(r, 8),
			Publisher:   colStr(r, 9),
			Edition:     colStr(r, 10),
			ISBN:        colStr(r, 11),
			PublishDate: colStr(r, 12),
			Price:       colStr(r, 13),
			Category:    colStr(r, 14),
		})
	}
	return out, nil
}

// ---------------------------------------------------------------- Notified Events

func (s *Store) IsEventNotified(ctx context.Context, key string) (bool, error) {
	rows, err := s.db.Query(ctx, "SELECT 1 FROM notified_events WHERE event_key = ? LIMIT 1", key)
	if err != nil {
		return false, err
	}
	return len(rows.Values) > 0, nil
}

func (s *Store) RecordEventNotified(ctx context.Context, key, kind string, notifiedAt int64) error {
	_, err := s.db.Execute(ctx,
		"INSERT OR REPLACE INTO notified_events(event_key, kind, notified_at) VALUES (?,?,?)",
		key, kind, notifiedAt)
	return err
}

// ---------------------------------------------------------------- Settings

const settingsKey = "app_settings"

func (s *Store) SaveSettings(ctx context.Context, cfg domain.Settings) error {
	cfg.TermStartDate = ""
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = s.db.Execute(ctx, "INSERT OR REPLACE INTO settings(key, value) VALUES (?,?)", settingsKey, string(raw))
	return err
}

func (s *Store) LoadSettings(ctx context.Context) (domain.Settings, error) {
	def := domain.DefaultSettings()
	rows, err := s.db.Query(ctx, "SELECT value FROM settings WHERE key = ?", settingsKey)
	if err != nil {
		return def, err
	}
	if len(rows.Values) == 0 {
		return def, nil
	}
	raw := colStr(rows.Values[0], 0)
	if raw == "" {
		return def, nil
	}
	if err := json.Unmarshal([]byte(raw), &def); err != nil {
		return domain.DefaultSettings(), err
	}
	if def.TermStartDates == nil {
		def.TermStartDates = map[string]string{}
	}
	if strings.TrimSpace(def.MoodleTokenMode) == "" {
		def.MoodleTokenMode = domain.MoodleModeMobileSync
	}
	if legacy := strings.TrimSpace(def.TermStartDate); legacy != "" {
		term := jwxt.CurrentTerm(time.Now())
		if strings.TrimSpace(def.ActiveXNM) != "" && strings.TrimSpace(def.ActiveXQM) != "" {
			term = domain.Term{XNM: strings.TrimSpace(def.ActiveXNM), XQM: strings.TrimSpace(def.ActiveXQM)}
		}
		key := jwxt.TermStartStorageKey(term)
		if strings.TrimSpace(def.TermStartDates[key]) == "" {
			def.TermStartDates[key] = legacy
		}
		def.TermStartDate = ""
	}
	return def, nil
}

// ---------------------------------------------------------------- plugin.KVStore

func (s *Store) GetPluginKV(ctx context.Context, pluginID, key string) (string, bool, error) {
	rows, err := s.db.Query(ctx,
		"SELECT value FROM plugin_kv WHERE plugin_id = ? AND key = ?", pluginID, key)
	if err != nil {
		return "", false, err
	}
	if len(rows.Values) == 0 {
		return "", false, nil
	}
	return colStr(rows.Values[0], 0), true, nil
}

func (s *Store) SetPluginKV(ctx context.Context, pluginID, key, value string) error {
	_, err := s.db.Execute(ctx,
		"INSERT OR REPLACE INTO plugin_kv(plugin_id, key, value, updated_at) VALUES (?,?,?,?)",
		pluginID, key, value, time.Now().UnixMilli())
	return err
}

func (s *Store) AppendAudit(ctx context.Context, entry plugin.AuditEntry) error {
	created := entry.CreatedAt
	if created.IsZero() {
		created = time.Now()
	}
	_, err := s.db.Execute(ctx, `INSERT INTO mcp_audit(
		plugin_id, tool, args_digest, result_code, source, duration_ms, nonce, created_at
	) VALUES (?,?,?,?,?,?,?,?)`,
		entry.PluginID, entry.Tool, entry.ArgsDigest, entry.ResultCode,
		entry.Source, entry.DurationMS, entry.Nonce, created.UnixMilli())
	return err
}

func (s *Store) ListAudit(ctx context.Context, pluginID string, limit int) ([]plugin.AuditEntry, error) {
	if limit <= 0 {
		limit = 100
	}
	var (
		rows sqlite.Rows
		err  error
	)
	if pluginID == "" {
		rows, err = s.db.Query(ctx, `SELECT id,plugin_id,tool,args_digest,result_code,source,duration_ms,nonce,created_at
			FROM mcp_audit ORDER BY id DESC LIMIT ?`, limit)
	} else {
		rows, err = s.db.Query(ctx, `SELECT id,plugin_id,tool,args_digest,result_code,source,duration_ms,nonce,created_at
			FROM mcp_audit WHERE plugin_id = ? ORDER BY id DESC LIMIT ?`, pluginID, limit)
	}
	if err != nil {
		return nil, err
	}
	out := make([]plugin.AuditEntry, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, plugin.AuditEntry{
			ID:         colInt64(r, 0),
			PluginID:   colStr(r, 1),
			Tool:       colStr(r, 2),
			ArgsDigest: colStr(r, 3),
			ResultCode: colStr(r, 4),
			Source:     colStr(r, 5),
			DurationMS: colInt64(r, 6),
			Nonce:      colStr(r, 7),
			CreatedAt:  time.UnixMilli(colInt64(r, 8)),
		})
	}
	return out, nil
}

func (s *Store) ClearAudit(ctx context.Context, pluginID string) error {
	if pluginID == "" {
		_, err := s.db.Execute(ctx, "DELETE FROM mcp_audit")
		return err
	}
	_, err := s.db.Execute(ctx, "DELETE FROM mcp_audit WHERE plugin_id = ?", pluginID)
	return err
}

// ClearUserData deletes cached academic data while preserving app settings and plugin configuration.
func (s *Store) ClearUserData(ctx context.Context) error {
	tables := []string{
		"courses", "grades", "exams",
		"moodle_courses", "moodle_assignments", "moodle_announcements", "moodle_quizzes", "moodle_files",
		"academic_overview", "curriculum_nodes", "curriculum_courses",
		"second_class_grades", "jwxt_messages", "filtered_courses", "textbooks", "notified_events",
	}
	stmts := make([]sqlite.Statement, len(tables))
	for i, t := range tables {
		stmts[i] = sqlite.Statement{SQL: "DELETE FROM " + t}
	}
	_, err := s.db.Transaction(ctx, stmts)
	return err
}

// ---------------------------------------------------------------- Helpers

func (s *Store) queryIDs(ctx context.Context, sql string, args ...any) ([]string, error) {
	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows.Values))
	for _, r := range rows.Values {
		if id := colStr(r, 0); id != "" {
			out = append(out, id)
		}
	}
	return out, nil
}

func colStr(row []any, i int) string {
	if i >= len(row) || row[i] == nil {
		return ""
	}
	if s, ok := row[i].(string); ok {
		return s
	}
	return fmt.Sprint(row[i])
}

func colInt64(row []any, i int) int64 {
	if i >= len(row) || row[i] == nil {
		return 0
	}
	switch v := row[i].(type) {
	case int64:
		return v
	case float64:
		return int64(v)
	default:
		return 0
	}
}

func colInt(row []any, i int) int { return int(colInt64(row, i)) }

func colFloat(row []any, i int) float64 {
	if i >= len(row) || row[i] == nil {
		return 0
	}
	switch v := row[i].(type) {
	case float64:
		return v
	case int64:
		return float64(v)
	default:
		return 0
	}
}

func colBool(row []any, i int) bool {
	return colInt64(row, i) != 0
}

// Ensure sentinel compatibility if callers inspect closed error.
func IsClosed(err error) bool {
	return errors.Is(err, sqlite.ErrClosed)
}
