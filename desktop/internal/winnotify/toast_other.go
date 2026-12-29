//go:build !windows

package winnotify

import (
	"context"

	"github.com/azurenigmas/scnujw/desktop/internal/notify"
)

// EnsureAUMID is unsupported on non-Windows platforms.
func EnsureAUMID(aumid, displayName, iconPath string) error {
	return ErrUnsupported
}

// Notifier is a stub on non-Windows platforms that always returns ErrUnsupported
// so FallbackBackend drops cleanly to MyGoBackend.
type Notifier struct{}

var _ notify.Backend = (*Notifier)(nil)

func New(opts Options) (*Notifier, error) {
	return nil, ErrUnsupported
}

func (n *Notifier) Name() string { return "winnotify" }

func (n *Notifier) Send(ctx context.Context, msg notify.Message) error {
	return ErrUnsupported
}

func (n *Notifier) Close(id string) error {
	return ErrUnsupported
}

func (n *Notifier) ClearAll() error {
	return ErrUnsupported
}
