package cert

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/session"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

const (
	SSOEntry = "https://sso.scnu.edu.cn/AccountService/openapi/auth.html?client_id=cdb03f1cb65b473e00ec8a5bd8f125eb" +
		"&response_type=code&redirect_url=https%3A%2F%2Fcertificate.scnu.edu.cn%2Fec%2Fuser%2Flogin"

	origin        = "https://certificate.scnu.edu.cn"
	apiBase       = origin + "/ec/private-xm"
	invalidToken  = "Invalid token"
	proveLevelOne = "9697464f-3923-48ef-b3b4-3bf8a2aa3e50"

	KindTranscript = 0
	KindProve      = 1
)

var (
	dispEncRe   = regexp.MustCompile(`(?i)filename\*\s*=\s*(?:UTF-8'')?([^;]+)`)
	dispPlainRe = regexp.MustCompile(`(?i)filename\s*=\s*"?([^";]+)"?`)
	badFileRe   = regexp.MustCompile(`[\\/:*?"<>|]`)
)

type certAccount struct {
	token      string
	userID     string
	schoolCode string
}

type invalidTokenErr struct {
	path string
}

func (e *invalidTokenErr) Error() string {
	return e.path + " 拒绝令牌（Invalid token）"
}

// Client is a read-only client for 校务行 (certificate.scnu.edu.cn/ec).
// The access token is kept strictly in memory and never written to disk.
type Client struct {
	session *session.Manager
	http    *http.Client
	mu      sync.Mutex
	account *certAccount
}

// NewClient constructs a Certificate API client using sess.
func NewClient(sess *session.Manager) *Client {
	hc := &http.Client{Timeout: 120 * time.Second}
	if sess != nil && sess.AuthClient() != nil {
		base := *sess.AuthClient()
		base.Timeout = 120 * time.Second
		hc = &base
	}
	return &Client{
		session: sess,
		http:    hc,
	}
}

// Clear drops the in-memory certificate token.
func (c *Client) Clear() {
	c.mu.Lock()
	c.account = nil
	c.mu.Unlock()
}

// FetchCertTypes lists available electronic certificate types.
func (c *Client) FetchCertTypes(ctx context.Context) ([]domain.CertType, error) {
	var out []domain.CertType
	err := c.authorized(ctx, func(acc certAccount) error {
		res, err := c.call(ctx, "/certificate/getUserCertList", mallMap(acc, nil), acc.token)
		if err != nil {
			return wrapStage("列表", err)
		}
		out = nil
		for _, row := range extractRows(res) {
			docNo := cText(row, "docNo")
			if docNo == "" {
				continue
			}
			title := cText(row, "title", "name")
			if title == "" {
				title = "电子证明"
			}
			out = append(out, domain.CertType{DocNo: docNo, Title: title})
		}
		return nil
	})
	return out, err
}

// FetchRecords lists certificate application/send records.
func (c *Client) FetchRecords(ctx context.Context) ([]domain.CertRecord, error) {
	var out []domain.CertRecord
	err := c.authorized(ctx, func(acc certAccount) error {
		res, err := c.call(ctx, "/certificate/getSendCertRecordList", mallMap(acc, nil), acc.token)
		if err != nil {
			return wrapStage("记录", err)
		}
		out = nil
		for _, row := range extractRows(res) {
			orderID := cText(row, "orderId")
			if orderID == "" {
				continue
			}
			title := cText(row, "title", "name")
			if title == "" {
				title = "电子证明"
			}
			out = append(out, domain.CertRecord{
				OrderID:    orderID,
				Title:      title,
				CreateTime: cText(row, "createTime"),
				Status:     cText(row, "tradeStatus", "status"),
			})
		}
		return nil
	})
	return out, err
}

// FetchCertImage returns the thumbnail image bytes for docNo.
func (c *Client) FetchCertImage(ctx context.Context, docNo string) ([]byte, error) {
	var data []byte
	err := c.authorized(ctx, func(acc certAccount) error {
		res, err := c.call(ctx, "/certificate/getCertImage", mallMap(acc, map[string]any{"docNo": docNo}), acc.token)
		if err != nil {
			return wrapStage("预览", err)
		}
		var candidate any = res
		if m, ok := res.(map[string]any); ok {
			if a, ok := m["data"].([]any); ok && len(a) > 0 {
				candidate = a[len(a)-1]
			}
		} else if a, ok := res.([]any); ok && len(a) > 0 {
			candidate = a[len(a)-1]
		}
		raw := ""
		switch v := candidate.(type) {
		case string:
			raw = v
		case map[string]any:
			raw = cText(v, "url", "imageUrl", "pdfImageUrl", "smallImageList", "data")
		}
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return wrapStage("预览", errors.New("预览图未返回"))
		}
		b, err := c.imageBytes(ctx, raw)
		if err != nil {
			return wrapStage("预览", err)
		}
		data = b
		return nil
	})
	return data, err
}

// FetchPrintDocs lists electronic transcript (KindTranscript) or proof (KindProve) document types.
func (c *Client) FetchPrintDocs(ctx context.Context, kind int) ([]domain.PrintDoc, error) {
	stage := "证明"
	if kind == KindTranscript {
		stage = "成绩单"
	}
	var out []domain.PrintDoc
	err := c.authorized(ctx, func(acc certAccount) error {
		res, err := c.call(ctx, "/electronicDocument/printType", mallMap(acc, map[string]any{"fileProperty": kind}), acc.token)
		if err != nil {
			return wrapStage(stage, err)
		}
		out = nil
		for _, row := range extractRows(res) {
			id := cText(row, "vcPrintTypeId")
			if id == "" {
				continue
			}
			title := cText(row, "printType", "title", "name")
			if title == "" {
				title = "电子文件"
			}
			out = append(out, domain.PrintDoc{ID: id, Title: title, Kind: kind})
		}
		return nil
	})
	return out, err
}

// FetchDocPreview fetches a preview image for a transcript or certificate PrintDoc.
func (c *Client) FetchDocPreview(ctx context.Context, doc domain.PrintDoc) ([]byte, error) {
	var data []byte
	err := c.authorized(ctx, func(acc certAccount) error {
		// Mirror official secondary menu call (non-fatal).
		if doc.Kind == KindTranscript {
			_, _ = c.call(ctx, "/electronicDocument/pmType", mallMap(acc, map[string]any{"fileProperty": doc.ID}), acc.token)
		} else {
			level := ""
			if doc.ID == proveLevelOne {
				level = "1"
			}
			_, _ = c.call(ctx, "/electronicDocument/proveMenu", mallMap(acc, map[string]any{
				"fileProperty": doc.ID,
				"menuLevel":    level,
			}), acc.token)
		}
		res, err := c.call(ctx, "/electronicDocument/getPdfPic", mallMap(acc, map[string]any{"fileProperty": doc.ID}), acc.token)
		if err != nil {
			return wrapStage("预览", err)
		}
		obj, _ := res.(map[string]any)
		raw := ""
		if obj != nil {
			switch v := obj["smallImageList"].(type) {
			case string:
				raw = v
			case []any:
				if len(v) > 0 {
					raw, _ = v[0].(string)
				}
			}
		}
		raw = strings.TrimSpace(raw)
		if raw == "" {
			hint := cText(obj, "checkField")
			if hint == "" {
				hint = "预览图未返回"
			}
			return wrapStage("预览", errors.New(hint))
		}
		b, err := c.imageBytes(ctx, raw)
		if err != nil {
			return wrapStage("预览", err)
		}
		data = b
		return nil
	})
	return data, err
}

// DownloadCert downloads a completed certificate file from an application record.
func (c *Client) DownloadCert(ctx context.Context, record domain.CertRecord, onProgress func(float64)) (*domain.CertDocument, error) {
	var doc *domain.CertDocument
	err := c.authorized(ctx, func(acc certAccount) error {
		q := url.Values{}
		q.Set("orderId", record.OrderID)
		q.Set("schoolCode", acc.schoolCode)
		q.Set("userId", acc.userID)
		q.Set("Authorization", acc.token)
		dlURL := apiBase + "/certificate/downloadCert?" + q.Encode()
		d, err := c.fetchDocument(ctx, dlURL, record.Title+".pdf", onProgress)
		if err != nil {
			return wrapStage("下载", err)
		}
		doc = d
		return nil
	})
	return doc, err
}

// ---------------------------------------------------------------- Auth & HTTP

func (c *Client) authorized(ctx context.Context, fn func(certAccount) error) error {
	c.mu.Lock()
	cur := c.account
	c.mu.Unlock()
	if cur == nil {
		acc, err := c.login(ctx, nil)
		if err != nil {
			return err
		}
		cur = acc
	}
	err := fn(*cur)
	var it *invalidTokenErr
	if errors.As(err, &it) {
		acc, lerr := c.login(ctx, cur)
		if lerr != nil {
			return lerr
		}
		if err2 := fn(*acc); err2 != nil {
			if errors.As(err2, &it) {
				return fmt.Errorf("新令牌仍被拒：%s", err2.Error())
			}
			return err2
		}
		return nil
	}
	return err
}

func (c *Client) login(ctx context.Context, stale *certAccount) (*certAccount, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.account != nil && (stale == nil || *c.account != *stale) {
		return c.account, nil
	}
	// Step 1: fetch schoolCode first (required by /login/user).
	schoolRes, err := c.call(ctx, "/school/getSchoolList", map[string]any{}, "")
	if err != nil {
		return nil, wrapStage("学校", err)
	}
	schools := extractRows(schoolRes)
	schoolCode := ""
	if len(schools) > 0 {
		schoolCode = cText(schools[0], "schoolCode")
	}
	if schoolCode == "" {
		return nil, wrapStage("学校", errors.New("学校列表未返回 schoolCode"))
	}

	// Step 2: obtain SSO authorization code.
	code, err := c.session.AuthorizeCode(ctx, SSOEntry)
	if err != nil {
		return nil, wrapStage("授权", err)
	}

	// Step 3: exchange code for in-memory token.
	res, err := c.call(ctx, "/login/user", map[string]any{
		"code":       code,
		"loginType":  "11",
		"schoolCode": schoolCode,
	}, "")
	if err != nil {
		var it *invalidTokenErr
		if errors.As(err, &it) {
			trace := strings.Join(c.session.LastAuthorizeTrace(), "\n")
			return nil, fmt.Errorf("登录：登录接口返回 Invalid token\n取码路径：\n%s", trace)
		}
		return nil, wrapStage("登录", err)
	}
	obj, ok := res.(map[string]any)
	if !ok {
		return nil, wrapStage("登录", errors.New("未返回结果"))
	}
	token := cText(obj, "token")
	if token == "" {
		return nil, wrapStage("登录", errors.New("未返回令牌"))
	}
	var user map[string]any
	if dataArr, ok := obj["data"].([]any); ok && len(dataArr) > 0 {
		user, _ = dataArr[0].(map[string]any)
	}
	if user == nil {
		user, _ = obj["data"].(map[string]any)
	}
	if user == nil {
		user, _ = obj["userInfo"].(map[string]any)
	}
	schoolCfg, _ := obj["schoolConfig"].(map[string]any)
	uid := cText(user, "userId", "id")
	sc := cText(schoolCfg, "schoolCode")
	if sc == "" {
		sc = cText(user, "schoolCode")
	}
	if uid == "" {
		return nil, wrapStage("登录", errors.New("未返回 userId"))
	}
	if sc == "" {
		return nil, wrapStage("登录", errors.New("未返回 schoolCode"))
	}
	acc := &certAccount{token: token, userID: uid, schoolCode: sc}
	c.account = acc
	return acc, nil
}

func (c *Client) call(ctx context.Context, path string, body map[string]any, token string) (any, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBase+path, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("loading", "1")
	req.Header.Set("Origin", origin)
	req.Header.Set("Referer", origin+"/ec/")
	if token != "" {
		req.Header.Set("X-Authorization", token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var root map[string]any
	if err := json.Unmarshal(b, &root); err != nil {
		return nil, errors.New("返回格式无法识别")
	}
	msg := cText(root, "errmsg")
	if msg == invalidToken {
		return nil, &invalidTokenErr{path: path}
	}
	errcode := cText(root, "errcode")
	switch errcode {
	case "1":
		return nil, nil
	case "1000", "1001", "-1100", "-2002", "-3000":
		if msg == "" {
			msg = "errcode " + errcode
		}
		return nil, errors.New(msg)
	default:
		if path == "/login/user" && errcode != "0" {
			if errcode == "" {
				errcode = "空"
			}
			if msg == "" {
				msg = "无 errmsg"
			}
			return nil, fmt.Errorf("errcode %s：%s", errcode, msg)
		}
		return root["result"], nil
	}
}

func (c *Client) imageBytes(ctx context.Context, raw string) ([]byte, error) {
	switch {
	case strings.HasPrefix(raw, "data:"):
		idx := strings.Index(raw, "base64,")
		if idx < 0 {
			return nil, errors.New("预览图 data URI 格式错误")
		}
		return base64.StdEncoding.DecodeString(raw[idx+7:])
	case strings.HasPrefix(raw, "https://") || strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "/"):
		target := raw
		if strings.HasPrefix(target, "/") {
			target = origin + target
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Referer", origin+"/ec/")
		resp, err := c.http.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("预览图下载失败 HTTP %d", resp.StatusCode)
		}
		b, err := io.ReadAll(resp.Body)
		if err != nil || len(b) == 0 {
			return nil, errors.New("预览图为空")
		}
		return b, nil
	default:
		return base64.StdEncoding.DecodeString(raw)
	}
}

func (c *Client) fetchDocument(ctx context.Context, rawURL, fallbackName string, onProgress func(float64)) (*domain.CertDocument, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Referer", origin+"/ec/")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if idx := strings.IndexByte(ct, ';'); idx >= 0 {
		ct = ct[:idx]
	}
	mime := strings.TrimSpace(strings.ToLower(ct))
	if strings.Contains(mime, "json") || strings.HasPrefix(mime, "text/") {
		b, _ := io.ReadAll(resp.Body)
		var root map[string]any
		_ = json.Unmarshal(b, &root)
		msg := cText(root, "errmsg")
		if msg == invalidToken {
			return nil, &invalidTokenErr{path: "/certificate/downloadCert"}
		}
		if msg == "" {
			msg = "服务器未返回文件"
		}
		return nil, errors.New(msg)
	}
	total := resp.ContentLength
	var out bytes.Buffer
	buf := make([]byte, 16*1024)
	var read int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			out.Write(buf[:n])
			read += int64(n)
			if onProgress != nil && total > 0 {
				p := float64(read) / float64(total)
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
			return nil, rerr
		}
	}
	name := fileNameOf(resp.Header.Get("Content-Disposition"), fallbackName)
	docType := mime
	if docType == "" || docType == "application/octet-stream" {
		if strings.HasSuffix(strings.ToLower(name), ".pdf") {
			docType = "application/pdf"
		} else {
			docType = "application/octet-stream"
		}
	}
	return &domain.CertDocument{
		Bytes:    out.Bytes(),
		FileName: name,
		Mime:     docType,
	}, nil
}

// ---------------------------------------------------------------- Helpers

func mallMap(acc certAccount, extra map[string]any) map[string]any {
	m := make(map[string]any, len(extra)+2)
	for k, v := range extra {
		m[k] = v
	}
	if n, err := strconv.ParseInt(acc.schoolCode, 10, 64); err == nil {
		m["schoolCode"] = n
	} else {
		m["schoolCode"] = acc.schoolCode
	}
	m["userId"] = acc.userID
	return m
}

func extractRows(res any) []map[string]any {
	var arr []any
	switch v := res.(type) {
	case []any:
		arr = v
	case map[string]any:
		arr, _ = v["data"].([]any)
	}
	out := make([]map[string]any, 0, len(arr))
	for _, el := range arr {
		if m, ok := el.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func cText(m map[string]any, keys ...string) string {
	if m == nil {
		return ""
	}
	for _, k := range keys {
		raw, ok := m[k]
		if !ok || raw == nil {
			continue
		}
		switch v := raw.(type) {
		case string:
			if s := strings.TrimSpace(v); s != "" {
				return s
			}
		case float64:
			return strconv.FormatInt(int64(v), 10)
		case bool:
			return strconv.FormatBool(v)
		}
	}
	return ""
}

func fileNameOf(disposition, fallback string) string {
	var raw string
	if m := dispEncRe.FindStringSubmatch(disposition); len(m) >= 2 {
		raw = m[1]
	} else if m := dispPlainRe.FindStringSubmatch(disposition); len(m) >= 2 {
		raw = m[1]
	}
	name := strings.TrimSpace(raw)
	if name != "" {
		if dec, err := url.QueryUnescape(name); err == nil {
			name = dec
		}
	}
	if name == "" {
		name = fallback
	}
	return badFileRe.ReplaceAllString(name, "_")
}

func wrapStage(stage string, err error) error {
	if err == nil {
		return nil
	}
	var it *invalidTokenErr
	if errors.As(err, &it) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("%s：%w", stage, err)
}
