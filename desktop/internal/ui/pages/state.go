package pages

import (
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/agentcfg"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
	"github.com/egoist/mygo/ui"
)

// Actions holds all side-effecting callbacks provided by internal/app to UI pages.
type Actions struct {
	OnLogin              func(account, password string)
	OnLogout             func()
	OnSyncAll            func()
	OnSyncMoodle         func()
	OnExportSchedulePDF  func()
	OnSetTermStartDate   func(term domain.Term, monday time.Time)
	OnResetTermStartDate func(term domain.Term)

	OnStartLanPairing          func()
	OnStopLanPairing           func()
	OnFetchMoodleTokenDirect   func()
	OnResetMoodleTokenExplicit func()
	OnSetMoodleTokenMode       func(mode string)

	OnDownloadMoodleFile   func(fileURL, fileName string)
	OnSelectTimetableTerm  func(term domain.Term)
	OnRefreshTimetableTerm func(term domain.Term)
	OnSelectTerm           func(term domain.Term)
	OnForceRefreshTerm   func(term domain.Term)
	OnLoadGradeDetail    func(grade domain.Grade)

	OnEnsureToolsTabLoaded func(tab int)
	OnRefreshAcademic      func()
	OnRefreshCert          func()
	OnPreviewCert          func(docNo string)
	OnPreviewPrintDoc      func(doc domain.PrintDoc)
	OnDownloadCert         func(record domain.CertRecord)
	OnRefreshTextbooks     func(term domain.Term)
	OnRefreshInbox         func()
	OnMarkMessageSeen      func(id string)
	OnMarkFilteredSeen     func(id string)

	OnRefreshEval    func()
	OnOpenEvalForm   func(course domain.EvalCourse)
	OnSaveEvalForm   func(course domain.EvalCourse, form domain.EvalForm)
	OnSubmitEvalForm func(course domain.EvalCourse, form domain.EvalForm)

	OnTogglePlugin     func(id string, enabled bool)
	OnConfigurePlugin  func(id string, patch map[string]any)
	OnRefreshPlugin    func(id string)
	OnSaveMoodleToken  func(raw string)
	OnClearPluginAudit func(id string)

	OnDetectAgents     func()
	OnImportAgent      func(id string, force bool)
	OnRemoveAgent      func(id string)
	OnCopyGenericJSON  func()
	OnCopyGenericTOML  func()
	OnExportDoubaoPack func()
	OnCopyDoubaoPrompt func()
	OnCopyText         func(text, toastMsg string)

	OnUpdateSettings   func(fn func(*domain.Settings))
	OnToggleWindowMode func()
	OnSetWindowMode    func(mode domain.WindowMode)
	OnGetMoodleToken   func() string
	OnOpenExternal     func(rawURL string)
	OnNavigate         func(route domain.Route)
	OnOpenInspector    func(title string, body func())
	OnCloseInspector   func()
	OnToast            func(msg string)
	OnToastAction      func(msg, actionLabel string, fn func())
	OnMinimizeToTray   func()
	OnShowMainWindow   func()
	OnQuit             func()
}

// State holds all reactive UI signals shared across pages and the application shell.
type State struct {
	Actions Actions

	// Auth & Global
	Route            *ui.Signal[domain.Route]
	LoggedIn         *ui.Signal[bool]
	StudentID        *ui.Signal[string]
	StudentName      *ui.Signal[string]
	AuthLoading      *ui.Signal[bool]
	AuthError        *ui.Signal[string]
	AuthBrokenReason *ui.Signal[string]
	Syncing          *ui.Signal[bool]
	LastSyncText     *ui.Signal[string]
	TrayTick         *ui.Signal[int]
	UnreadCount      *ui.Signal[int]
	WindowWidth      *ui.Signal[float32]
	CompactVertical  *ui.Signal[bool]
	InspectorOpen    *ui.Signal[bool]
	HubSubPage       *ui.Signal[string] // vertical mode subpage: "", "moodle", "grades", "exams", "academic", "cert", "textbooks", "inbox", "eval", "plugins"

	// Settings
	Settings *ui.Signal[domain.Settings]

	// Timetable
	TimetableTerm    *ui.Signal[domain.Term]
	Courses          *ui.Signal[[]domain.Course] // always currentTerm courses (tray/reminders)
	TimetableCourses *ui.Signal[[]domain.Course] // non-current previewed term courses
	TimetableLoading *ui.Signal[bool]
	TimetableError   *ui.Signal[string]
	CurrentWeek      *ui.Signal[int]
	TodayWeek        *ui.Signal[int]
	SelectedCourse   *ui.Signal[*domain.Course]

	// Moodle & LAN Pairing
	MoodleCourses          *ui.Signal[[]domain.MoodleCourse]
	MoodleSelectedCourseID *ui.Signal[int64] // 0 = all courses
	MoodleTab              *ui.Signal[int]   // 0=assignments, 1=announcements, 2=files, 3=quizzes
	Assignments            *ui.Signal[[]domain.Assignment]
	Announcements          *ui.Signal[[]domain.Announcement]
	Quizzes                *ui.Signal[[]domain.Quiz]
	MoodleFiles            *ui.Signal[[]domain.MoodleFile]
	MoodleErrors           *ui.Signal[map[string]string]
	SelectedAssignment     *ui.Signal[*domain.Assignment]
	DownloadingID          *ui.Signal[string]
	PairingActive          *ui.Signal[bool]
	PairingQRPng           *ui.Signal[[]byte]
	PairingExpiresAt       *ui.Signal[int64] // unix ms
	PairingStatus          *ui.Signal[string]
	PairingError           *ui.Signal[string]

	// Grades & Exams
	GradesTab          *ui.Signal[int] // 0=grades, 1=exams, 2=second-class
	Terms              *ui.Signal[[]domain.Term]
	SelectedTerm       *ui.Signal[domain.Term]
	TermLoading        *ui.Signal[bool]
	Grades             *ui.Signal[[]domain.Grade]
	SecondClassGrades  *ui.Signal[[]domain.SecondClassGrade]
	Exams              *ui.Signal[[]domain.Exam]
	SelectedGrade      *ui.Signal[*domain.Grade]
	GradeDetails       *ui.Signal[[]domain.GradeDetailItem]
	GradeDetailLoading *ui.Signal[bool]

	// Tools (Academic / Cert / Textbook / Inbox / Eval)
	ToolsTab          *ui.Signal[int] // 0..4
	AcademicOverview  *ui.Signal[*domain.AcademicOverview]
	CurriculumNodes   *ui.Signal[[]domain.CurriculumNode]
	CurriculumCourses *ui.Signal[[]domain.CurriculumCourse]
	AcademicLoading   *ui.Signal[bool]
	AcademicError     *ui.Signal[string]

	CertTypes        *ui.Signal[[]domain.CertType]
	CertRecords      *ui.Signal[[]domain.CertRecord]
	PrintDocs        *ui.Signal[[]domain.PrintDoc]
	CertPreviewBytes *ui.Signal[[]byte]
	CertPreviewTitle *ui.Signal[string]
	CertLoading      *ui.Signal[bool]
	CertError        *ui.Signal[string]

	Textbooks       *ui.Signal[[]domain.Textbook]
	TextbookLoading *ui.Signal[bool]

	Messages        *ui.Signal[[]domain.JwxtMessage]
	FilteredCourses *ui.Signal[[]domain.FilteredCourse]
	InboxTab        *ui.Signal[int] // 0=unread, 1=read, 2=filtered

	EvalCourses        *ui.Signal[[]domain.EvalCourse]
	EvalStats          *ui.Signal[domain.EvalStats]
	SelectedEvalCourse *ui.Signal[*domain.EvalCourse]
	EvalForm           *ui.Signal[*domain.EvalForm]
	EvalLoading        *ui.Signal[bool]
	EvalError          *ui.Signal[string]

	// Plugins & MCP
	PluginEnabled    *ui.Signal[bool]
	PluginStatus     *ui.Signal[plugin.Status]
	PluginTools      *ui.Signal[[]plugin.Tool]
	PluginConfig     *ui.Signal[map[string]any]
	PluginAudits     *ui.Signal[[]plugin.AuditEntry]
	AgentStatuses    *ui.Signal[[]agentcfg.AgentInfo]
	MoodleTokenBound *ui.Signal[bool]
	MoodleTokenBusy  *ui.Signal[bool]
	MCPExePath       *ui.Signal[string]
	DoubaoExporting  *ui.Signal[bool]
}

// NewState initializes all signals with safe zero defaults.
func NewState() *State {
	return &State{
		Route:                  ui.NewSignal(domain.RouteLogin),
		LoggedIn:               ui.NewSignal(false),
		StudentID:              ui.NewSignal(""),
		StudentName:            ui.NewSignal(""),
		AuthLoading:            ui.NewSignal(false),
		AuthError:              ui.NewSignal(""),
		AuthBrokenReason:       ui.NewSignal(""),
		Syncing:                ui.NewSignal(false),
		LastSyncText:           ui.NewSignal(""),
		TrayTick:               ui.NewSignal(0),
		UnreadCount:            ui.NewSignal(0),
		WindowWidth:            ui.NewSignal[float32](980),
		CompactVertical:        ui.NewSignal(false),
		InspectorOpen:          ui.NewSignal(false),
		HubSubPage:             ui.NewSignal(""),
		Settings:               ui.NewSignalFunc(domain.DefaultSettings(), nil),
		TimetableTerm:          ui.NewSignal(domain.Term{}),
		Courses:                ui.NewSignalFunc([]domain.Course(nil), nil),
		TimetableCourses:       ui.NewSignalFunc([]domain.Course(nil), nil),
		TimetableLoading:       ui.NewSignal(false),
		TimetableError:         ui.NewSignal(""),
		CurrentWeek:            ui.NewSignal(1),
		TodayWeek:              ui.NewSignal(1),
		SelectedCourse:         ui.NewSignal[*domain.Course](nil),
		MoodleCourses:          ui.NewSignalFunc([]domain.MoodleCourse(nil), nil),
		MoodleSelectedCourseID: ui.NewSignal[int64](0),
		MoodleTab:              ui.NewSignal(0),
		Assignments:            ui.NewSignalFunc([]domain.Assignment(nil), nil),
		Announcements:          ui.NewSignalFunc([]domain.Announcement(nil), nil),
		Quizzes:                ui.NewSignalFunc([]domain.Quiz(nil), nil),
		MoodleFiles:            ui.NewSignalFunc([]domain.MoodleFile(nil), nil),
		MoodleErrors:           ui.NewSignalFunc(map[string]string{}, nil),
		SelectedAssignment:     ui.NewSignal[*domain.Assignment](nil),
		DownloadingID:          ui.NewSignal(""),
		PairingActive:          ui.NewSignal(false),
		PairingQRPng:           ui.NewSignalFunc([]byte(nil), nil),
		PairingExpiresAt:       ui.NewSignal[int64](0),
		PairingStatus:          ui.NewSignal(""),
		PairingError:           ui.NewSignal(""),
		GradesTab:              ui.NewSignal(0),
		Terms:                  ui.NewSignalFunc([]domain.Term(nil), nil),
		SelectedTerm:           ui.NewSignal(domain.Term{}),
		TermLoading:            ui.NewSignal(false),
		Grades:                 ui.NewSignalFunc([]domain.Grade(nil), nil),
		SecondClassGrades:      ui.NewSignalFunc([]domain.SecondClassGrade(nil), nil),
		Exams:                  ui.NewSignalFunc([]domain.Exam(nil), nil),
		SelectedGrade:          ui.NewSignal[*domain.Grade](nil),
		GradeDetails:           ui.NewSignalFunc([]domain.GradeDetailItem(nil), nil),
		GradeDetailLoading:     ui.NewSignal(false),
		ToolsTab:               ui.NewSignal(0),
		AcademicOverview:       ui.NewSignal[*domain.AcademicOverview](nil),
		CurriculumNodes:        ui.NewSignalFunc([]domain.CurriculumNode(nil), nil),
		CurriculumCourses:      ui.NewSignalFunc([]domain.CurriculumCourse(nil), nil),
		AcademicLoading:        ui.NewSignal(false),
		AcademicError:          ui.NewSignal(""),
		CertTypes:              ui.NewSignalFunc([]domain.CertType(nil), nil),
		CertRecords:            ui.NewSignalFunc([]domain.CertRecord(nil), nil),
		PrintDocs:              ui.NewSignalFunc([]domain.PrintDoc(nil), nil),
		CertPreviewBytes:       ui.NewSignalFunc([]byte(nil), nil),
		CertPreviewTitle:       ui.NewSignal(""),
		CertLoading:            ui.NewSignal(false),
		CertError:              ui.NewSignal(""),
		Textbooks:              ui.NewSignalFunc([]domain.Textbook(nil), nil),
		TextbookLoading:        ui.NewSignal(false),
		Messages:               ui.NewSignalFunc([]domain.JwxtMessage(nil), nil),
		FilteredCourses:        ui.NewSignalFunc([]domain.FilteredCourse(nil), nil),
		InboxTab:               ui.NewSignal(0),
		EvalCourses:            ui.NewSignalFunc([]domain.EvalCourse(nil), nil),
		EvalStats:              ui.NewSignal(domain.EvalStats{}),
		SelectedEvalCourse:     ui.NewSignal[*domain.EvalCourse](nil),
		EvalForm:               ui.NewSignal[*domain.EvalForm](nil),
		EvalLoading:            ui.NewSignal(false),
		EvalError:              ui.NewSignal(""),
		PluginEnabled:          ui.NewSignal(true),
		PluginStatus:           ui.NewSignalFunc(plugin.Status{State: plugin.Stopped}, nil),
		PluginTools:            ui.NewSignalFunc([]plugin.Tool(nil), nil),
		PluginConfig:           ui.NewSignalFunc(map[string]any{}, nil),
		PluginAudits:           ui.NewSignalFunc([]plugin.AuditEntry(nil), nil),
		AgentStatuses:          ui.NewSignalFunc([]agentcfg.AgentInfo(nil), nil),
		MoodleTokenBound:       ui.NewSignal(false),
		MoodleTokenBusy:        ui.NewSignal(false),
		MCPExePath:             ui.NewSignal(""),
		DoubaoExporting:        ui.NewSignal(false),
	}
}
