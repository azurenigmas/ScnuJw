package moodle

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/azurenigmas/scnujw/desktop/internal/core/session"
)

// API is the REST client for SCNU Moodle (砺儒云) using wstoken.
type API struct {
	session *session.Manager
}

// NewAPI creates a Moodle REST API client.
func NewAPI(sess *session.Manager) *API {
	return &API{session: sess}
}

// Token returns the current vaulted Moodle wstoken.
func (a *API) Token() string {
	if a.session == nil || a.session.Vault() == nil {
		return ""
	}
	return a.session.Vault().MoodleWsToken()
}

// Call invokes a Moodle REST webservice function and returns the raw JSON payload.
func (a *API) Call(ctx context.Context, wsfunc string, params url.Values) (json.RawMessage, error) {
	tok := a.Token()
	if tok == "" {
		return nil, errors.New("砺儒云密钥未绑定")
	}
	q := url.Values{}
	q.Set("wstoken", tok)
	q.Set("moodlewsrestformat", "json")
	q.Set("wsfunction", wsfunc)
	for k, vals := range params {
		for _, v := range vals {
			q.Add(k, v)
		}
	}
	endpoint := session.MoodleBase + "/webservice/rest/server.php?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := a.session.AuthClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("砺儒云请求失败 HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil, errors.New("砺儒云接口返回空响应")
	}
	if !json.Valid(body) {
		return nil, errors.New("砺儒云响应不是有效 JSON")
	}
	var errObj struct {
		Exception string `json:"exception"`
		ErrorCode string `json:"errorcode"`
		Message   string `json:"message"`
	}
	if strings.HasPrefix(trimmed, "{") && json.Unmarshal(body, &errObj) == nil && errObj.Exception != "" {
		return nil, fmt.Errorf("%s: %s", errObj.ErrorCode, errObj.Message)
	}
	return json.RawMessage(body), nil
}

// WithToken appends wstoken to rawURL if absent.
func (a *API) WithToken(rawURL string) string {
	if rawURL == "" {
		return rawURL
	}
	tok := a.Token()
	if tok == "" || strings.Contains(strings.ToLower(rawURL), "token=") {
		return rawURL
	}
	if strings.Contains(rawURL, "?") {
		return rawURL + "&token=" + url.QueryEscape(tok)
	}
	return rawURL + "?token=" + url.QueryEscape(tok)
}

// AssignmentFileURL validates and normalizes a Moodle pluginfile URL without token.
func (a *API) AssignmentFileURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	if !strings.EqualFold(u.Scheme, "https") ||
		!strings.EqualFold(u.Hostname(), "moodle.scnu.edu.cn") ||
		(u.Port() != "" && u.Port() != "443") ||
		u.User != nil {
		return ""
	}
	p := u.EscapedPath()
	switch {
	case p == "/pluginfile.php" || strings.HasPrefix(p, "/pluginfile.php/"):
		u.Path = "/webservice" + u.Path
		u.RawPath = ""
	case p == "/webservice/pluginfile.php" || strings.HasPrefix(p, "/webservice/pluginfile.php/"):
	default:
		return ""
	}
	u.Fragment = ""
	q := u.Query()
	for k := range q {
		if strings.EqualFold(k, "token") || strings.EqualFold(k, "wstoken") {
			delete(q, k)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// AuthorizeAssignmentFile returns a normalized assignment file URL with the current wstoken attached.
func (a *API) AuthorizeAssignmentFile(rawURL string) string {
	norm := a.AssignmentFileURL(rawURL)
	if norm == "" {
		return ""
	}
	tok := a.Token()
	if tok == "" {
		return ""
	}
	u, err := url.Parse(norm)
	if err != nil {
		return ""
	}
	q := u.Query()
	q.Set("token", tok)
	u.RawQuery = q.Encode()
	return u.String()
}

// DownloadFile downloads a Moodle resource over HTTPS atomically into destPath.
func (a *API) DownloadFile(ctx context.Context, rawURL, destPath string, onProgress func(float64)) error {
	target := a.WithToken(rawURL)
	u, err := url.Parse(target)
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return fmt.Errorf("moodle: refusing non-HTTPS download URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	resp, err := a.session.SlowClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("下载失败 HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(destPath), ".moodle-dl-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	buf := make([]byte, 32*1024)
	var written int64
	total := resp.ContentLength
	for {
		if err := ctx.Err(); err != nil {
			cleanup()
			return err
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := tmp.Write(buf[:n]); werr != nil {
				cleanup()
				return werr
			}
			written += int64(n)
			if onProgress != nil && total > 0 {
				p := float64(written) / float64(total)
				if p > 1 {
					p = 1
				}
				onProgress(p)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			cleanup()
			return rerr
		}
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}
