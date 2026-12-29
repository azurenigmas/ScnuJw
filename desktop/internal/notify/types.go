package notify

import "context"

type Kind string

const (
	KindClass        Kind = "class"
	KindDeadline     Kind = "deadline"
	KindGrade        Kind = "grade"
	KindAnnouncement Kind = "announcement"
	KindMessage      Kind = "message"
	KindAuth         Kind = "auth"
	KindPlugin       Kind = "plugin"
)

type Priority int

const (
	PrioritySilent Priority = iota
	PriorityNormal
	PriorityReminder
)

type Message struct {
	ID          string
	Group       string
	Kind        Kind
	Priority    Priority
	Title       string
	Body        string
	DeepLink    string
	ActionLabel string
	ImagePNG    []byte
}

type Backend interface {
	Name() string
	Send(ctx context.Context, msg Message) error
	Close(id string) error
	ClearAll() error
}

type DeepLink struct {
	Target string // "timetable" | "assign" | "course" | "grades" | "inbox" | "login" | "plugins"
	ID     string
}
