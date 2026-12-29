package notify

import (
	"net/url"
	"strings"
)

const DeepLinkScheme = "scnujw"

// ParseDeepLink parses a scnujw:// URL into a typed DeepLink.
// Supported routes:
//   - scnujw://assign/<id>
//   - scnujw://course/<id>
//   - scnujw://grades
//   - scnujw://inbox
//   - scnujw://login
//   - scnujw://plugins
//   - scnujw://timetable
func ParseDeepLink(raw string) (DeepLink, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return DeepLink{}, false
	}

	u, err := url.Parse(raw)
	if err != nil {
		return DeepLink{}, false
	}
	if !strings.EqualFold(u.Scheme, DeepLinkScheme) {
		return DeepLink{}, false
	}
	if u.User != nil {
		return DeepLink{}, false
	}

	target := strings.ToLower(strings.TrimSpace(u.Host))
	path := strings.Trim(u.EscapedPath(), "/")

	switch target {
	case "assign", "course":
		if path == "" || strings.Contains(path, "/") {
			return DeepLink{}, false
		}
		id, err := url.PathUnescape(path)
		if err != nil || strings.TrimSpace(id) == "" {
			return DeepLink{}, false
		}
		return DeepLink{Target: target, ID: id}, true

	case "grades", "inbox", "login", "plugins", "timetable":
		if path != "" {
			return DeepLink{}, false
		}
		return DeepLink{Target: target}, true

	default:
		return DeepLink{}, false
	}
}

// BuildDeepLink constructs a canonical scnujw:// URL for target and optional id.
// Returns an empty string if target is unsupported or a required id is missing.
func BuildDeepLink(target, id string) string {
	target = strings.ToLower(strings.TrimSpace(target))
	id = strings.TrimSpace(id)

	switch target {
	case "assign", "course":
		if id == "" {
			return ""
		}
		return DeepLinkScheme + "://" + target + "/" + url.PathEscape(id)

	case "grades", "inbox", "login", "plugins", "timetable":
		return DeepLinkScheme + "://" + target

	default:
		return ""
	}
}
