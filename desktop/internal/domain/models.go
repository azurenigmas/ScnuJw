package domain

import "time"

// Term represents an academic year and semester code in SCNU 正方教务.
// XQM: "3" = 第一学期, "12" = 第二学期, "16" = 第三学期.
type Term struct {
	XNM string `json:"xnm"`
	XQM string `json:"xqm"`
}

func (t Term) Label() string {
	if t.XNM == "" {
		return ""
	}
	sem := ""
	switch t.XQM {
	case "3":
		sem = "第1学期"
	case "12":
		sem = "第2学期"
	case "16":
		sem = "第3学期"
	default:
		sem = t.XQM
	}
	return t.XNM + " " + sem
}

type Course struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Code         string `json:"code"`
	DayOfWeek    int    `json:"day_of_week"`
	StartSection int    `json:"start_section"`
	EndSection   int    `json:"end_section"`
	WeekMask     int    `json:"week_mask"`
	WeeksText    string `json:"weeks_text"`
	Room         string `json:"room"`
	Campus       string `json:"campus"`
	Teacher      string `json:"teacher"`
	Credit       string `json:"credit"`
	Category     string `json:"category"`
	ExamMode     string `json:"exam_mode"`
	ClassName    string `json:"class_name"`
	XNM          string `json:"xnm"`
	XQM          string `json:"xqm"`
}

type Grade struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Code       string  `json:"code"`
	Score      string  `json:"score"`
	ScoreValue float64 `json:"score_value"`
	GPA        float64 `json:"gpa"`
	Credit     float64 `json:"credit"`
	CourseType string  `json:"course_type"`
	ExamMode   string  `json:"exam_mode"`
	XNM        string  `json:"xnm"`
	XQM        string  `json:"xqm"`
	JxbID      string  `json:"jxb_id"`
	XhID       string  `json:"xh_id"`
}

type GradeDetailItem struct {
	Name   string `json:"name"`
	Ratio  string `json:"ratio"`
	Score  string `json:"score"`
}

type Exam struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	TimeText  string `json:"time_text"`
	Timestamp int64  `json:"timestamp"`
	Location  string `json:"location"`
	Seat      string `json:"seat"`
	ExamType  string `json:"exam_type"`
	XNM       string `json:"xnm"`
	XQM       string `json:"xqm"`
}

type MoodleCourse struct {
	ID        int64  `json:"id"`
	FullName  string `json:"full_name"`
	ShortName string `json:"short_name"`
}

type AssignmentAttachment struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Size     int64  `json:"size"`
	MimeType string `json:"mime_type"`
}

type Assignment struct {
	ID              string                 `json:"id"`
	CourseID        int64                  `json:"course_id"`
	CourseName      string                 `json:"course_name"`
	Name            string                 `json:"name"`
	Intro           string                 `json:"intro"`
	DueDate         int64                  `json:"due_date"` // unix milliseconds
	Submitted       bool                   `json:"submitted"`
	Graded          bool                   `json:"graded"`
	GradeText       string                 `json:"grade_text"`
	AttachmentsJSON string                 `json:"attachments_json"`
	Attachments     []AssignmentAttachment `json:"attachments,omitempty"`
}

type Announcement struct {
	ID         string `json:"id"`
	CourseID   int64  `json:"course_id"`
	CourseName string `json:"course_name"`
	Subject    string `json:"subject"`
	Author     string `json:"author"`
	Created    int64  `json:"created"` // unix milliseconds
	Message    string `json:"message"`
}

type Quiz struct {
	ID         string `json:"id"`
	CourseID   int64  `json:"course_id"`
	CourseName string `json:"course_name"`
	Name       string `json:"name"`
	OpenDate   int64  `json:"open_date"`  // unix milliseconds
	CloseDate  int64  `json:"close_date"` // unix milliseconds
}

type MoodleFile struct {
	ID         string `json:"id"`
	CourseID   int64  `json:"course_id"`
	CourseName string `json:"course_name"`
	Section    string `json:"section"`
	FileName   string `json:"file_name"`
	FileURL    string `json:"file_url"`
	Size       int64  `json:"size"`
	MimeType   string `json:"mime_type"`
}

type AcademicOverview struct {
	GPA              string  `json:"gpa"`
	PlannedCount     int     `json:"planned_count"`
	PassedCount      int     `json:"passed_count"`
	FailedCount      int     `json:"failed_count"`
	NotTakenCount    int     `json:"not_taken_count"`
	InProgressCount  int     `json:"in_progress_count"`
	ExtraPassedCount int     `json:"extra_passed_count"`
	ExtraFailedCount int     `json:"extra_failed_count"`
	StatTime         string  `json:"stat_time"`
	RequiredCredits  float64 `json:"required_credits"`
	EarnedCredits    float64 `json:"earned_credits"`
	FetchedAt        int64   `json:"fetched_at"`
}

type CurriculumNode struct {
	ID              string  `json:"id"`
	ParentID        string  `json:"parent_id"`
	Depth           int     `json:"depth"`
	SortIndex       int     `json:"sort_index"`
	Name            string  `json:"name"`
	RequiredCredits float64 `json:"required_credits"`
	EarnedCredits   float64 `json:"earned_credits"`
	MissingCredits  float64 `json:"missing_credits"`
	Logic           string  `json:"logic"`
	Satisfied       bool    `json:"satisfied"`
	CourseTotal     int     `json:"course_total"`
	CoursePassed    int     `json:"course_passed"`
}

type CurriculumCourse struct {
	ID            string `json:"id"`
	NodeID        string `json:"node_id"`
	SortIndex     int    `json:"sort_index"`
	Status        string `json:"status"`
	TermText      string `json:"term_text"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	Credit        string `json:"credit"`
	BestScore     string `json:"best_score"`
	GPA           string `json:"gpa"`
	SuggestedTerm string `json:"suggested_term"`
}

type SecondClassGrade struct {
	ID        string `json:"id"`
	XNM       string `json:"xnm"`
	XQM       string `json:"xqm"`
	TermText  string `json:"term_text"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	ClassName string `json:"class_name"`
	Teacher   string `json:"teacher"`
	College   string `json:"college"`
	Hours     string `json:"hours"`
	Score     string `json:"score"`
	Remark    string `json:"remark"`
	Category  string `json:"category"`
	Belonging string `json:"belonging"`
}

type JwxtMessage struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Content   string `json:"content"`
	Role      string `json:"role"`
	CreatedAt string `json:"created_at"`
	Read      bool   `json:"read"`
	SeenAt    int64  `json:"seen_at"`
}

type FilteredCourse struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Code       string `json:"code"`
	Teacher    string `json:"teacher"`
	ClassName  string `json:"class_name"`
	Time       string `json:"time"`
	Place      string `json:"place"`
	Mode       string `json:"mode"`
	SelectedAt string `json:"selected_at"`
	SeenAt     int64  `json:"seen_at"`
}

type Textbook struct {
	ID          string `json:"id"`
	XNM         string `json:"xnm"`
	XQM         string `json:"xqm"`
	CourseName  string `json:"course_name"`
	CourseCode  string `json:"course_code"`
	ClassName   string `json:"class_name"`
	Teacher     string `json:"teacher"`
	BookName    string `json:"book_name"`
	Author      string `json:"author"`
	Publisher   string `json:"publisher"`
	Edition     string `json:"edition"`
	ISBN        string `json:"isbn"`
	PublishDate string `json:"publish_date"`
	Price       string `json:"price"`
	Category    string `json:"category"`
}

type CertType struct {
	DocNo string `json:"doc_no"`
	Title string `json:"title"`
}

type CertRecord struct {
	OrderID    string `json:"order_id"`
	Title      string `json:"title"`
	CreateTime string `json:"create_time"`
	Status     string `json:"status"`
}

type PrintDoc struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  int    `json:"kind"` // 0 transcript, 1 prove
}

type CertDocument struct {
	Bytes    []byte
	FileName string
	Mime     string
}

type EvalCourse struct {
	JxbID       string `json:"jxb_id"`
	KchID       string `json:"kch_id"`
	JghID       string `json:"jgh_id"`
	Xsdm        string `json:"xsdm"`
	Tjzt        string `json:"tjzt"` // "1" submitted, "0" saved, else pending
	StatusText  string `json:"status_text"`
	Teacher     string `json:"teacher"`
	CourseName  string `json:"course_name"`
	ClassName   string `json:"class_name"`
	Xsmc        string `json:"xsmc"`
	PjmbmcbID   string `json:"pjmbmcb_id"`
	Sfcjlrjs    string `json:"sfcjlrjs"`
}

func (e EvalCourse) Submitted() bool { return e.Tjzt == "1" }
func (e EvalCourse) Key() string     { return e.JxbID + "|" + e.JghID }

type EvalStats struct {
	Saved     int `json:"saved"`
	Submitted int `json:"submitted"`
	Pending   int `json:"pending"`
}

type EvalOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type EvalIndicator struct {
	Title     string       `json:"title"`
	PjzbxmID  string       `json:"pjzbxm_id"`
	PfdjdmbID string       `json:"pfdjdmb_id"`
	ZsmbmcbID string       `json:"zsmbmcb_id"`
	Required  bool         `json:"required"`
	Options   []EvalOption `json:"options"`
	Selected  string       `json:"selected"`
}

type EvalForm struct {
	XspfbID        string          `json:"xspfb_id"`
	Pjmbmc         string          `json:"pjmbmc"`
	PjmbmcbID      string          `json:"pjmbmcb_id"`
	ParentPjzbxmID string          `json:"parent_pjzbxm_id"`
	Indicators     []EvalIndicator `json:"indicators"`
	Comment        string          `json:"comment"`
	CourseInfo     string          `json:"course_info"`
}

type SyncDiff struct {
	NewGrades        []Grade        `json:"new_grades"`
	NewExams         []Exam         `json:"new_exams"`
	NewAssignments   []Assignment   `json:"new_assignments"`
	NewAnnouncements []Announcement `json:"new_announcements"`
	NewMessages      []JwxtMessage  `json:"new_messages"`
}

func (d SyncDiff) IsEmpty() bool {
	return len(d.NewGrades) == 0 &&
		len(d.NewExams) == 0 &&
		len(d.NewAssignments) == 0 &&
		len(d.NewAnnouncements) == 0 &&
		len(d.NewMessages) == 0
}

func (d SyncDiff) Merge(other SyncDiff) SyncDiff {
	return SyncDiff{
		NewGrades:        append(append([]Grade(nil), d.NewGrades...), other.NewGrades...),
		NewExams:         append(append([]Exam(nil), d.NewExams...), other.NewExams...),
		NewAssignments:   append(append([]Assignment(nil), d.NewAssignments...), other.NewAssignments...),
		NewAnnouncements: append(append([]Announcement(nil), d.NewAnnouncements...), other.NewAnnouncements...),
		NewMessages:      append(append([]JwxtMessage(nil), d.NewMessages...), other.NewMessages...),
	}
}

type SyncOutcome struct {
	Diff                   SyncDiff          `json:"diff"`
	Failures               map[string]string `json:"failures"`
	AuthRequiresUserAction bool              `json:"auth_requires_user_action"`
	AuthMessage            string            `json:"auth_message"`
	AcademicStale          bool              `json:"academic_stale"`
	SyncedAt               time.Time         `json:"synced_at"`
}

const (
	MoodleModeMobileSync = "mobile_sync"
	MoodleModeStandalone = "standalone"
)

type WindowBounds struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type ThemeMode string

const (
	ThemeSystem ThemeMode = "system"
	ThemeLight  ThemeMode = "light"
	ThemeDark   ThemeMode = "dark"
)

type MotionMode string

const (
	MotionSystem  MotionMode = "system"
	MotionFull    MotionMode = "full"
	MotionReduced MotionMode = "reduced"
	MotionOff     MotionMode = "off"
)

type NotifyStyle string

const (
	NotifyNative  NotifyStyle = "native"
	NotifyCompact NotifyStyle = "compact"
)

type WindowMode string

const (
	WindowStandard WindowMode = "standard"
	WindowVertical WindowMode = "vertical"
)

type Route string

const (
	RouteLogin     Route = "login"
	RouteTimetable Route = "timetable"
	RouteMoodle    Route = "moodle"
	RouteGrades    Route = "grades"
	RouteTools     Route = "tools"
	RoutePlugins   Route = "plugins"
	RouteSettings  Route = "settings"
)

type Settings struct {
	Theme             ThemeMode         `json:"theme"`
	Motion            MotionMode        `json:"motion"`
	WindowMode        WindowMode        `json:"window_mode"` // "standard" | "vertical"
	HideFreeDays      bool              `json:"hide_free_days"`
	SyncIntervalMin   int               `json:"sync_interval_min"` // 0 = manual, 15, 30, 60
	CloseToTray       bool              `json:"close_to_tray"`
	OpenAtLogin       bool              `json:"open_at_login"`
	NotifyEnabled     bool              `json:"notify_enabled"`
	NotifyGrades      bool              `json:"notify_grades"`
	NotifyExams       bool              `json:"notify_exams"`
	NotifyMoodle      bool              `json:"notify_moodle"`
	NotifyMessages    bool              `json:"notify_messages"`
	NotifyStyle       NotifyStyle       `json:"notify_style"`
	ClassReminder     bool              `json:"class_reminder"`
	ToolsTab          int               `json:"tools_tab"`
	ActiveXNM         string            `json:"active_xnm"`
	ActiveXQM         string            `json:"active_xqm"`
	TermStartDates    map[string]string `json:"term_start_dates,omitempty"` // key: "semester_start_<xnm>_<xqm>" -> "YYYY-MM-DD"
	TermStartDate     string            `json:"term_start_date,omitempty"`  // deprecated: migrated to TermStartDates on LoadSettings
	LastSyncAt        int64             `json:"last_sync_at"`
	LastBgSyncAt      int64             `json:"last_bg_sync_at"`
	LastBgSyncSummary string            `json:"last_bg_sync_summary"`
	AuthBrokenReason  string            `json:"auth_broken_reason"`
	AcademicFetchedAt int64             `json:"academic_fetched_at"`
	MoodleTokenMode   string            `json:"moodle_token_mode"` // "mobile_sync" | "standalone"
	StandardWinBounds *WindowBounds     `json:"standard_win_bounds,omitempty"`
	VerticalWinBounds *WindowBounds     `json:"vertical_win_bounds,omitempty"`
}

func DefaultSettings() Settings {
	return Settings{
		Theme:           ThemeSystem,
		Motion:          MotionSystem,
		WindowMode:      WindowStandard,
		HideFreeDays:    false,
		SyncIntervalMin: 30,
		CloseToTray:     true,
		OpenAtLogin:     false,
		NotifyEnabled:   true,
		NotifyGrades:    true,
		NotifyExams:     true,
		NotifyMoodle:    true,
		NotifyMessages:  true,
		NotifyStyle:     NotifyNative,
		ClassReminder:   true,
		ToolsTab:        0,
		TermStartDates:  map[string]string{},
		MoodleTokenMode: MoodleModeMobileSync,
	}
}
