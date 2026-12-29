package winnotify

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"strings"

	"github.com/azurenigmas/scnujw/desktop/internal/notify"
)

const (
	// AUMID is the AppUserModelID registered under HKCU\Software\Classes\AppUserModelId.
	AUMID = "com.azur.scnujw.desktop"
	// DisplayName is the display name shown by Windows Notification Center.
	DisplayName = "ScnuJw"

	maxToastTagLen = 64
)

// ErrUnsupported is returned on non-Windows platforms.
var ErrUnsupported = errors.New("winnotify: native toast unsupported on this platform")

// Options configures the Windows Toast notifier backend.
type Options struct {
	AUMID       string
	DisplayName string
	IconPath    string
}

func (o Options) withDefaults() Options {
	if strings.TrimSpace(o.AUMID) == "" {
		o.AUMID = AUMID
	}
	if strings.TrimSpace(o.DisplayName) == "" {
		o.DisplayName = DisplayName
	}
	return o
}

// BuildToastXML builds a Windows 10/11 ToastGeneric XML payload for msg.
// All dynamic values are XML-escaped to prevent markup injection.
func BuildToastXML(msg notify.Message) string {
	var b strings.Builder
	b.Grow(256 + len(msg.Title) + len(msg.Body) + len(msg.DeepLink))

	b.WriteString(`<toast`)
	if msg.Priority == notify.PriorityReminder {
		b.WriteString(` scenario="reminder"`)
	}
	if link := strings.TrimSpace(msg.DeepLink); link != "" {
		b.WriteString(` activationType="protocol" launch="`)
		b.WriteString(escapeXML(link))
		b.WriteString(`"`)
	}
	b.WriteString(`>`)

	b.WriteString(`<visual><binding template="ToastGeneric">`)
	b.WriteString(`<text>`)
	b.WriteString(escapeXML(msg.Title))
	b.WriteString(`</text>`)
	if msg.Body != "" {
		b.WriteString(`<text>`)
		b.WriteString(escapeXML(msg.Body))
		b.WriteString(`</text>`)
	}
	b.WriteString(`</binding></visual>`)

	if msg.Priority == notify.PrioritySilent {
		b.WriteString(`<audio silent="true"/>`)
	}

	if link := strings.TrimSpace(msg.DeepLink); link != "" {
		label := strings.TrimSpace(msg.ActionLabel)
		if label == "" {
			label = "打开"
		}
		b.WriteString(`<actions><action content="`)
		b.WriteString(escapeXML(label))
		b.WriteString(`" activationType="protocol" arguments="`)
		b.WriteString(escapeXML(link))
		b.WriteString(`"/></actions>`)
	}

	b.WriteString(`</toast>`)
	return b.String()
}

func escapeXML(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

// toastTag normalizes a notification ID to fit WinRT's 64-character Tag limit.
func toastTag(id string) string {
	return fitToastKey(id)
}

// toastGroup normalizes a notification group to fit WinRT's 64-character Group limit.
func toastGroup(group string, kind notify.Kind) string {
	g := strings.TrimSpace(group)
	if g == "" {
		g = string(kind)
	}
	if g == "" {
		g = "default"
	}
	return fitToastKey(g)
}

func fitToastKey(s string) string {
	if len(s) <= maxToastTagLen {
		return s
	}
	sum := sha256.Sum256([]byte(s))
	suffix := "-" + hex.EncodeToString(sum[:8]) // 17 chars
	return s[:maxToastTagLen-len(suffix)] + suffix
}
