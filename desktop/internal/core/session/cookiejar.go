package session

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type persistedCookie struct {
	Name      string `json:"n"`
	Value     string `json:"v"`
	ExpiresAt int64  `json:"e"` // unix milliseconds
	Domain    string `json:"d"`
	Path      string `json:"p"`
	HostOnly  bool   `json:"h"`
	Secure    bool   `json:"s"`
	HTTPOnly  bool   `json:"o"`
}

// MultiDomainCookieJar maintains persistent cookies across sso / jwxt / moodle domains.
type MultiDomainCookieJar struct {
	reader     func() string
	writer     func(string)
	debounce   time.Duration
	mu         sync.Mutex
	store      map[string][]*http.Cookie
	hostOnly   map[string]bool // key: domain|path|name
	dirty      bool
	flushTimer *time.Timer
}

// NewMultiDomainCookieJar creates a cookie jar backed by reader/writer snapshot functions.
func NewMultiDomainCookieJar(reader func() string, writer func(string), debounce time.Duration) *MultiDomainCookieJar {
	j := &MultiDomainCookieJar{
		reader:   reader,
		writer:   writer,
		debounce: debounce,
		store:    make(map[string][]*http.Cookie),
		hostOnly: make(map[string]bool),
	}
	j.restore()
	return j
}

func normalizeDomain(d string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(d), "."))
}

func cookieKey(domain, path, name string) string {
	return domain + "|" + path + "|" + name
}

func (j *MultiDomainCookieJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	if len(cookies) == 0 || u == nil {
		return
	}
	now := time.Now()
	j.mu.Lock()
	defer j.mu.Unlock()

	for _, incoming := range cookies {
		if incoming == nil || incoming.Name == "" {
			continue
		}
		isHostOnly := strings.TrimSpace(incoming.Domain) == ""
		dom := normalizeDomain(incoming.Domain)
		if dom == "" {
			dom = normalizeDomain(u.Hostname())
		}
		path := incoming.Path
		if path == "" || !strings.HasPrefix(path, "/") {
			path = defaultPath(u.Path)
		}

		// Compute expiration matching browser semantics.
		var exp time.Time
		switch {
		case incoming.MaxAge < 0:
			exp = now.Add(-time.Second)
		case incoming.MaxAge > 0:
			exp = now.Add(time.Duration(incoming.MaxAge) * time.Second)
		case !incoming.Expires.IsZero():
			exp = incoming.Expires
		default:
			// Session cookie: retain for 24h locally (same spirit as OkHttp persistent jar).
			exp = now.Add(24 * time.Hour)
		}

		cp := &http.Cookie{
			Name:     incoming.Name,
			Value:    incoming.Value,
			Domain:   dom,
			Path:     path,
			Expires:  exp,
			Secure:   incoming.Secure,
			HttpOnly: incoming.HttpOnly,
		}

		list := j.store[dom]
		filtered := list[:0]
		for _, c := range list {
			if c.Name == cp.Name && c.Path == cp.Path {
				continue
			}
			filtered = append(filtered, c)
		}
		if exp.After(now) {
			filtered = append(filtered, cp)
			j.hostOnly[cookieKey(dom, path, cp.Name)] = isHostOnly
		} else {
			delete(j.hostOnly, cookieKey(dom, path, cp.Name))
		}
		j.store[dom] = filtered
	}
	j.schedulePersistLocked()
}

func (j *MultiDomainCookieJar) Cookies(u *url.URL) []*http.Cookie {
	if u == nil {
		return nil
	}
	now := time.Now()
	host := normalizeDomain(u.Hostname())
	reqPath := u.Path
	if reqPath == "" {
		reqPath = "/"
	}
	isHTTPS := strings.EqualFold(u.Scheme, "https")

	j.mu.Lock()
	defer j.mu.Unlock()

	var out []*http.Cookie
	pruned := false
	for dom, list := range j.store {
		if host != dom && !strings.HasSuffix(host, "."+dom) {
			continue
		}
		alive := list[:0]
		for _, c := range list {
			if !c.Expires.After(now) {
				delete(j.hostOnly, cookieKey(dom, c.Path, c.Name))
				pruned = true
				continue
			}
			alive = append(alive, c)
			if j.hostOnly[cookieKey(dom, c.Path, c.Name)] && host != dom {
				continue
			}
			if c.Secure && !isHTTPS {
				continue
			}
			if !pathMatches(reqPath, c.Path) {
				continue
			}
			out = append(out, &http.Cookie{Name: c.Name, Value: c.Value})
		}
		j.store[dom] = alive
	}
	if pruned {
		j.schedulePersistLocked()
	}
	return out
}

// CookiesFor returns all non-expired cookies matching host.
func (j *MultiDomainCookieJar) CookiesFor(host string) []*http.Cookie {
	norm := normalizeDomain(host)
	now := time.Now()
	j.mu.Lock()
	defer j.mu.Unlock()
	var out []*http.Cookie
	for dom, list := range j.store {
		if norm == dom || strings.HasSuffix(norm, "."+dom) {
			for _, c := range list {
				if c.Expires.After(now) {
					cp := *c
					out = append(out, &cp)
				}
			}
		}
	}
	return out
}

// HasSession reports whether host has at least one non-expired cookie.
func (j *MultiDomainCookieJar) HasSession(host string) bool {
	return len(j.CookiesFor(host)) > 0
}

// Flush immediately persists pending cookie changes to the backing snapshot store.
func (j *MultiDomainCookieJar) Flush() {
	j.mu.Lock()
	if j.flushTimer != nil {
		j.flushTimer.Stop()
		j.flushTimer = nil
	}
	if !j.dirty {
		j.mu.Unlock()
		return
	}
	j.dirty = false
	serialized := j.serializeLocked()
	writer := j.writer
	j.mu.Unlock()
	if writer != nil {
		writer(serialized)
	}
}

// Clear removes all cookies from memory and the backing snapshot store.
func (j *MultiDomainCookieJar) Clear() {
	j.mu.Lock()
	if j.flushTimer != nil {
		j.flushTimer.Stop()
		j.flushTimer = nil
	}
	j.dirty = false
	j.store = make(map[string][]*http.Cookie)
	j.hostOnly = make(map[string]bool)
	writer := j.writer
	j.mu.Unlock()
	if writer != nil {
		writer("")
	}
}

func (j *MultiDomainCookieJar) schedulePersistLocked() {
	j.dirty = true
	if j.writer == nil {
		return
	}
	if j.debounce <= 0 {
		serialized := j.serializeLocked()
		j.dirty = false
		writer := j.writer
		// Caller holds mu; writing directly is safe when writer is fast (e.g. tests).
		writer(serialized)
		return
	}
	if j.flushTimer != nil {
		j.flushTimer.Stop()
	}
	j.flushTimer = time.AfterFunc(j.debounce, func() {
		j.Flush()
	})
}

func (j *MultiDomainCookieJar) serializeLocked() string {
	arr := make([]persistedCookie, 0)
	for dom, list := range j.store {
		for _, c := range list {
			arr = append(arr, persistedCookie{
				Name:      c.Name,
				Value:     c.Value,
				ExpiresAt: c.Expires.UnixMilli(),
				Domain:    normalizeDomain(dom),
				Path:      c.Path,
				HostOnly:  j.hostOnly[cookieKey(dom, c.Path, c.Name)],
				Secure:    c.Secure,
				HTTPOnly:  c.HttpOnly,
			})
		}
	}
	b, err := json.Marshal(arr)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func (j *MultiDomainCookieJar) restore() {
	if j.reader == nil {
		return
	}
	raw := strings.TrimSpace(j.reader())
	if raw == "" {
		return
	}
	var arr []persistedCookie
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return
	}
	now := time.Now()
	j.mu.Lock()
	defer j.mu.Unlock()
	j.store = make(map[string][]*http.Cookie)
	j.hostOnly = make(map[string]bool)
	for _, pc := range arr {
		exp := time.UnixMilli(pc.ExpiresAt)
		if !exp.After(now) || pc.Name == "" {
			continue
		}
		dom := normalizeDomain(pc.Domain)
		path := pc.Path
		if path == "" {
			path = "/"
		}
		c := &http.Cookie{
			Name:     pc.Name,
			Value:    pc.Value,
			Expires:  exp,
			Domain:   dom,
			Path:     path,
			Secure:   pc.Secure,
			HttpOnly: pc.HTTPOnly,
		}
		list := j.store[dom]
		filtered := list[:0]
		for _, existing := range list {
			if existing.Name == c.Name && existing.Path == c.Path {
				continue
			}
			filtered = append(filtered, existing)
		}
		filtered = append(filtered, c)
		j.store[dom] = filtered
		j.hostOnly[cookieKey(dom, path, c.Name)] = pc.HostOnly
	}
}

func defaultPath(p string) string {
	if p == "" || !strings.HasPrefix(p, "/") {
		return "/"
	}
	idx := strings.LastIndexByte(p, '/')
	if idx <= 0 {
		return "/"
	}
	return p[:idx]
}

func pathMatches(reqPath, cookiePath string) bool {
	if reqPath == cookiePath {
		return true
	}
	if strings.HasPrefix(reqPath, cookiePath) {
		if strings.HasSuffix(cookiePath, "/") || reqPath[len(cookiePath)] == '/' {
			return true
		}
	}
	return false
}
