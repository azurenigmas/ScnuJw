package notify

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/egoist/mygo"
)

// MyGoBackend implements Backend using MyGo's built-in notification API.
// On Windows this renders as a notification-area balloon shown as a toast.
type MyGoBackend struct {
	mu     sync.Mutex
	active map[string]*mygo.Notification
}

var _ Backend = (*MyGoBackend)(nil)

func NewMyGoBackend() *MyGoBackend {
	return &MyGoBackend{
		active: make(map[string]*mygo.Notification),
	}
}

func (b *MyGoBackend) Name() string { return "mygo" }

func mapPriorityToMyGo(p Priority) (silent bool, level mygo.NotificationLevel) {
	switch p {
	case PrioritySilent:
		return true, mygo.NotificationPassive
	case PriorityReminder:
		return false, mygo.NotificationTimeSensitive
	default:
		return false, mygo.NotificationActive
	}
}

func (b *MyGoBackend) Send(ctx context.Context, msg Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	silent, level := mapPriorityToMyGo(msg.Priority)
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID:     msg.ID,
		Group:  msg.Group,
		Title:  msg.Title,
		Body:   msg.Body,
		Silent: silent,
		Level:  level,
		Image:  msg.ImagePNG,
	})
	if err := n.ShowContext(ctx); err != nil {
		return err
	}
	b.mu.Lock()
	b.active[n.ID()] = n
	b.mu.Unlock()
	return nil
}

func (b *MyGoBackend) Close(id string) error {
	if id == "" {
		return nil
	}
	b.mu.Lock()
	n, ok := b.active[id]
	if ok {
		delete(b.active, id)
	}
	b.mu.Unlock()

	if ok && n != nil {
		n.Close()
		return nil
	}
	// Allows closing a notification shown by a previous run.
	mygo.NewNotification(mygo.NotificationOptions{ID: id}).Close()
	return nil
}

func (b *MyGoBackend) ClearAll() error {
	b.mu.Lock()
	clear(b.active)
	b.mu.Unlock()
	mygo.ClearNotifications()
	return nil
}

// FallbackBackend tries Primary first and transparently falls back to Secondary
// when Primary returns a non-context error.
type FallbackBackend struct {
	Primary   Backend
	Secondary Backend
	Logger    *slog.Logger

	mu       sync.Mutex
	sentVia  map[string]Backend
}

var _ Backend = (*FallbackBackend)(nil)

func NewFallbackBackend(primary, secondary Backend, logger *slog.Logger) *FallbackBackend {
	return &FallbackBackend{
		Primary:   primary,
		Secondary: secondary,
		Logger:    logger,
		sentVia:   make(map[string]Backend),
	}
}

func (f *FallbackBackend) log() *slog.Logger {
	if f.Logger != nil {
		return f.Logger
	}
	return slog.Default()
}

func (f *FallbackBackend) Name() string {
	switch {
	case f.Primary != nil && f.Secondary != nil:
		return f.Primary.Name() + "->" + f.Secondary.Name()
	case f.Primary != nil:
		return f.Primary.Name()
	case f.Secondary != nil:
		return f.Secondary.Name()
	default:
		return "none"
	}
}

func (f *FallbackBackend) Send(ctx context.Context, msg Message) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.Primary != nil {
		err := f.Primary.Send(ctx, msg)
		if err == nil {
			f.recordBackend(msg.ID, f.Primary)
			return nil
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		if f.Secondary == nil {
			return err
		}
		f.log().Warn("notify: primary backend failed, falling back to secondary",
			"primary", f.Primary.Name(),
			"secondary", f.Secondary.Name(),
			"id", msg.ID,
			"err", err,
		)
	}
	if f.Secondary == nil {
		return errors.New("notify: no backend configured")
	}
	if err := f.Secondary.Send(ctx, msg); err != nil {
		return err
	}
	f.recordBackend(msg.ID, f.Secondary)
	return nil
}

func (f *FallbackBackend) Close(id string) error {
	if id == "" {
		return nil
	}
	f.mu.Lock()
	target, known := f.sentVia[id]
	if known {
		delete(f.sentVia, id)
	}
	f.mu.Unlock()

	if known && target != nil {
		return target.Close(id)
	}
	if f.Primary != nil {
		err := f.Primary.Close(id)
		if err == nil {
			return nil
		}
		if f.Secondary != nil {
			f.log().Warn("notify: primary Close failed, falling back to secondary",
				"primary", f.Primary.Name(),
				"secondary", f.Secondary.Name(),
				"id", id,
				"err", err,
			)
			return f.Secondary.Close(id)
		}
		return err
	}
	if f.Secondary != nil {
		return f.Secondary.Close(id)
	}
	return nil
}

func (f *FallbackBackend) ClearAll() error {
	f.mu.Lock()
	clear(f.sentVia)
	f.mu.Unlock()

	var pErr, sErr error
	if f.Primary != nil {
		pErr = f.Primary.ClearAll()
	}
	if f.Secondary != nil {
		sErr = f.Secondary.ClearAll()
	}
	if pErr != nil && f.Secondary != nil && sErr == nil {
		f.log().Warn("notify: primary ClearAll failed, secondary succeeded",
			"primary", f.Primary.Name(),
			"secondary", f.Secondary.Name(),
			"err", pErr,
		)
		return nil
	}
	if pErr != nil && sErr != nil {
		return errors.Join(pErr, sErr)
	}
	if pErr != nil {
		return pErr
	}
	return sErr
}

func (f *FallbackBackend) recordBackend(id string, b Backend) {
	if id == "" || b == nil {
		return
	}
	f.mu.Lock()
	f.sentVia[id] = b
	f.mu.Unlock()
}
