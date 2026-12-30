package jwxt

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/session"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

var (
	digitsRe     = regexp.MustCompile(`\d+`)
	year4Re      = regexp.MustCompile(`\d{4}`)
	examTimeRes  = []*regexp.Regexp{
		regexp.MustCompile(`(\d{4})-(\d{1,2})-(\d{1,2})[ T(（]?(\d{1,2}):(\d{2})`),
		regexp.MustCompile(`(\d{4})/(\d{1,2})/(\d{1,2})\s*(\d{1,2}):(\d{2})`),
		regexp.MustCompile(`(\d{4})年(\d{1,2})月(\d{1,2})日\D*(\d{1,2}):(\d{2})`),
	}
	scheduleFields = []string{
		"sj", "cd", "js", "jszc", "jxb", "jxbzc", "xkrs", "xkbz", "kcxszc", "zhxs", "zxs", "khfs", "ksfs",
		"xf", "skfsmc", "kch", "zfj", "cxbj", "kcxz", "kcbj", "kczxs", "bklxdjmc", "zyhxkcbj", "cdlbmc",
		"ktmc", "qqqh", "skpthyh",
	}
)

// API provides access to SCNU 正方教务 business endpoints (timetable, grades, exams,
// extras, academic progress, textbooks, messages, filtered courses, and evaluation).
type API struct {
	session *session.Manager
	base    string
}

// NewAPI constructs a JWXT API client using sess.
func NewAPI(sess *session.Manager) *API {
	return &API{
		session: sess,
		base:    session.JwxtBase,
	}
}

// FetchTimetable fetches courses for the given academic year and semester code.
func (a *API) FetchTimetable(ctx context.Context, xnm, xqm string) ([]domain.Course, error) {
	page := a.base + "/kbcx/xskbcx_cxXskbcxIndex.html?gnmkdm=N2151&layout=default"
	a.warmUp(ctx, page)

	postURL := a.base + "/kbcx/xskbcx_cxXsKb.html?gnmkdm=N2151"
	getURL := postURL + "&xnm=" + url.QueryEscape(xnm) + "&xqm=" + url.QueryEscape(xqm)

	form := url.Values{}
	form.Set("xnm", xnm)
	form.Set("xqm", xqm)
	form.Set("kzlx", "ck")

	tryReq := func(req *http.Request) ([]domain.Course, error) {
		body, err := a.exec(req, true)
		if err != nil {
			return nil, err
		}
		return parseTimetableJSON(body, xnm, xqm)
	}

	var lastErr error
	var emptyValid []domain.Course

	// Candidate 1: POST
	req1, err := http.NewRequestWithContext(ctx, http.MethodPost, postURL, strings.NewReader(form.Encode()))
	if err == nil {
		req1.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req1.Header.Set("X-Requested-With", "XMLHttpRequest")
		req1.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
		req1.Header.Set("Referer", page)
		if courses, err := tryReq(req1); err == nil {
			if len(courses) > 0 {
				return courses, nil
			}
			emptyValid = courses
		} else {
			lastErr = err
		}
	}

	// Candidate 2: GET fallback
	req2, err := http.NewRequestWithContext(ctx, http.MethodGet, getURL, nil)
	if err == nil {
		req2.Header.Set("X-Requested-With", "XMLHttpRequest")
		req2.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
		req2.Header.Set("Referer", page)
		if courses, err := tryReq(req2); err == nil {
			if len(courses) > 0 {
				return courses, nil
			}
			emptyValid = courses
		} else {
			lastErr = err
		}
	}

	if emptyValid != nil {
		return emptyValid, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("课表查询失败")
}

// FetchGrades fetches grades for term.
func (a *API) FetchGrades(ctx context.Context, term domain.Term) ([]domain.Grade, error) {
	page := a.base + "/cjcx/cjcx_cxDgXscj.html?gnmkdm=N305005&layout=default"
	a.warmUp(ctx, page)

	endpoints := []string{
		a.base + "/cjcx/cjcx_cxXsgrcj.html?doType=query&gnmkdm=N305005",
		a.base + "/cjcx/cjcx_cxDgXscj.html?doType=query&gnmkdm=N305005",
	}
	var lastErr error
	for _, ep := range endpoints {
		form := url.Values{}
		form.Set("xnm", term.XNM)
		form.Set("xqm", term.XQM)
		form.Set("kcbj", "")
		form.Set("_search", "false")
		form.Set("nd", strconv.FormatInt(time.Now().UnixMilli(), 10))
		form.Set("queryModel.showCount", "200")
		form.Set("queryModel.currentPage", "1")
		form.Set("queryModel.sortName", "")
		form.Set("queryModel.sortOrder", "asc")
		form.Set("time", "0")

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, strings.NewReader(form.Encode()))
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
		req.Header.Set("Referer", page)

		body, err := a.exec(req, true)
		if err != nil {
			lastErr = err
			continue
		}
		grades, err := parseGradesJSON(body, term)
		if err != nil {
			lastErr = err
			continue
		}
		return grades, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("成绩查询失败")
}

// FetchGradeDetail fetches component breakdown (平时 / 期中 / 期末) for a grade.
func (a *API) FetchGradeDetail(ctx context.Context, grade domain.Grade) ([]domain.GradeDetailItem, error) {
	if strings.TrimSpace(grade.JxbID) == "" {
		return nil, errors.New("该课程缺少教学班信息，请先同步成绩")
	}
	page := a.base + "/cjcx/cjcx_cxDgXscj.html?gnmkdm=N305005&layout=default"
	ep := a.base + "/cjcx/cjcx_cxCjxqGjh.html?gnmkdm=N305005"

	form := url.Values{}
	form.Set("jxb_id", grade.JxbID)
	form.Set("xnm", grade.XNM)
	form.Set("xqm", grade.XQM)
	form.Set("xh_id", grade.XhID)
	form.Set("kcmc", grade.Name)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Accept", "text/html, */*; q=0.01")
	req.Header.Set("Referer", page)

	htmlBody, err := a.exec(req, false)
	if err != nil {
		return nil, err
	}
	if looksLikeLogin(htmlBody) {
		return nil, &session.SessionExpiredError{Message: "教务会话已失效，请重新登录", RequiresUserAction: true}
	}
	return parseGradeDetailHTML(htmlBody), nil
}

// FetchExams fetches exams for term.
func (a *API) FetchExams(ctx context.Context, term domain.Term) ([]domain.Exam, error) {
	page := a.base + "/kwgl/kscx_cxXsksxxIndex.html?gnmkdm=N358105&layout=default"
	a.warmUp(ctx, page)

	endpoints := []string{
		a.base + "/kwgl/kscx_cxXsksxxIndex.html?doType=query&gnmkdm=N358105",
		a.base + "/kwgl/kscx_cxXsksxx.html?doType=query&gnmkdm=N358105",
	}
	var lastErr error
	for _, ep := range endpoints {
		form := url.Values{}
		form.Set("xnm", term.XNM)
		form.Set("xqm", term.XQM)
		form.Set("cx_xnm", term.XNM)
		form.Set("cx_xqm", term.XQM)
		form.Set("ksmcdmb_id", "")
		form.Set("kch", "")
		form.Set("kc", "")
		form.Set("ksrq", "")
		form.Set("kkbm_id", "")
		form.Set("_search", "false")
		form.Set("nd", strconv.FormatInt(time.Now().UnixMilli(), 10))
		form.Set("queryModel.showCount", "100")
		form.Set("queryModel.currentPage", "1")
		form.Set("queryModel.sortName", "")
		form.Set("queryModel.sortOrder", "asc")
		form.Set("time", "0")

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, strings.NewReader(form.Encode()))
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
		req.Header.Set("Referer", page)

		body, err := a.exec(req, true)
		if err != nil {
			lastErr = err
			continue
		}
		exams, err := parseExamsJSON(body, term)
		if err != nil {
			lastErr = err
			continue
		}
		return exams, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("考试查询失败")
}

// FetchSchedulePDF downloads the server-generated timetable PDF bytes.
func (a *API) FetchSchedulePDF(ctx context.Context, xnm, xqm string) ([]byte, error) {
	page := a.base + "/kbcx/xskbcx_cxXskbcxIndex.html?gnmkdm=N2151&layout=default"
	a.warmUp(ctx, page)

	kbURL := fmt.Sprintf("%s/kbcx/xskbcx_cxXsKb.html?gnmkdm=N2151&xnm=%s&xqm=%s", a.base, url.QueryEscape(xnm), url.QueryEscape(xqm))
	kbReq, err := http.NewRequestWithContext(ctx, http.MethodGet, kbURL, nil)
	if err != nil {
		return nil, err
	}
	kbReq.Header.Set("X-Requested-With", "XMLHttpRequest")
	kbReq.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	kbReq.Header.Set("Referer", page)
	kbBody, err := a.exec(kbReq, true)
	if err != nil {
		return nil, err
	}
	root, err := parseJSONAny(kbBody)
	if err != nil {
		return nil, errors.New("未取到学生信息，无法导出课表")
	}
	xsxx := jChild(asObj(root), "xsxx")
	if xsxx == nil {
		return nil, errors.New("未取到学生信息，无法导出课表")
	}

	fieldForm := url.Values{}
	fieldForm.Set("kbzl", "xscx")
	fieldForm.Set("doType", "query")
	fieldReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base+"/kbdy/bjkbdy_cxKbzdxsxx.html", strings.NewReader(fieldForm.Encode()))
	shown := map[string]bool{}
	if err == nil {
		fieldReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		fieldReq.Header.Set("X-Requested-With", "XMLHttpRequest")
		fieldReq.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
		fieldReq.Header.Set("Referer", page)
		if body, err := a.exec(fieldReq, true); err == nil {
			if parsed, err := parseJSONAny(body); err == nil {
				for _, el := range asArr(parsed) {
					obj := asObj(el)
					if zdm := jText(obj, "ZDM"); zdm != "" {
						shown[zdm] = jText(obj, "SFXS") == "1"
					}
				}
			}
		}
	}

	year := jText(xsxx, "XNM")
	if year == "" {
		year = xnm
	}
	sem := jText(xsxx, "XQM")
	if sem == "" {
		sem = xqm
	}
	fields := url.Values{}
	fields.Set("xnm", year)
	fields.Set("xqm", sem)
	fields.Set("xnmc", jText(xsxx, "XNMC"))
	fields.Set("xqmmc", jText(xsxx, "XQMMC"))
	fields.Set("jgmc", jText(xsxx, "JGMC"))
	fields.Set("xm", jText(xsxx, "XM"))
	fields.Set("xxdm", jText(xsxx, "XXDM"))
	for _, f := range scheduleFields {
		fields.Set("xszd."+f, strconv.FormatBool(shown[f]))
	}
	fields.Set("modelList[0].xnm", year)
	fields.Set("modelList[0].xqm", sem)
	fields.Set("modelList[0].xnmc", jText(xsxx, "XNMC"))
	fields.Set("modelList[0].xqmmc", jText(xsxx, "XQMMC"))
	fields.Set("modelList[0].xh_id", jText(xsxx, "XH_ID"))
	fields.Set("modelList[0].xh", jText(xsxx, "XH"))
	fields.Set("modelList[0].xm", jText(xsxx, "XM"))
	fields.Set("modelList[0].bjmc", jText(xsxx, "BJMC"))
	fields.Set("modelList[0].xsdm", "")
	fields.Set("xsdm", "")
	fields.Set("modelList[0].kclbdm", "")
	fields.Set("modelList[0].kclxdm", "")
	fields.Set("kclbdm", "")
	fields.Set("kclxdm", "")

	policyFields := url.Values{}
	for k, v := range fields {
		policyFields[k] = append([]string(nil), v...)
	}
	policyFields.Set("kzlx", "dy")
	policyReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base+"/kbdy/bjkbdy_cxXnxqsfkz.html", strings.NewReader(policyFields.Encode()))
	if err != nil {
		return nil, err
	}
	policyReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	policyReq.Header.Set("X-Requested-With", "XMLHttpRequest")
	policyReq.Header.Set("Referer", page)
	policyBody, err := a.exec(policyReq, false)
	if err != nil {
		return nil, err
	}
	if strings.Contains(policyBody, "true") {
		return nil, errors.New("该学年学期课表当前时间段不允许打印")
	}

	dlReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base+"/kbcx/xskbcx_cxXsShcPdf.html?doType=table", strings.NewReader(fields.Encode()))
	if err != nil {
		return nil, err
	}
	dlReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	dlReq.Header.Set("Accept", "application/pdf,*/*")
	dlReq.Header.Set("Referer", page)

	resp, err := a.session.BusinessClient().Do(dlReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("教务请求失败 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if len(data) <= 4 || !bytes.Equal(data[:4], []byte("%PDF")) {
		sample := string(data[:min(len(data), 8192)])
		if looksLikeLogin(sample) {
			return nil, &session.SessionExpiredError{Message: "教务会话已失效，请重新登录", RequiresUserAction: true}
		}
		return nil, errors.New("教务没有返回 PDF 文件")
	}
	return data, nil
}

// ---------------------------------------------------------------- Internal helpers

func (a *API) warmUp(ctx context.Context, rawURL string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := a.session.BusinessClient().Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 256*1024))
	_ = resp.Body.Close()
}

func (a *API) exec(req *http.Request, expectJSON bool) (string, error) {
	resp, err := a.session.BusinessClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("教务请求失败 HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	body := string(b)
	if strings.TrimSpace(body) == "" {
		return "", errors.New("教务接口返回空响应")
	}
	if expectJSON && strings.HasPrefix(strings.TrimSpace(body), "<") {
		if looksLikeLogin(body) {
			return "", &session.SessionExpiredError{Message: "教务会话已失效，请重新登录", RequiresUserAction: true}
		}
		return "", errors.New("教务接口返回了网页而不是数据")
	}
	return body, nil
}

func looksLikeLogin(body string) bool {
	return strings.Contains(body, "login_slogin") ||
		strings.Contains(body, "AccountService/user/login.html") ||
		strings.Contains(body, `name="account"`) ||
		strings.Contains(body, `name='account'`)
}

// ---------------------------------------------------------------- Pure Parsers

func parseTimetableJSON(body, xnm, xqm string) ([]domain.Course, error) {
	root, err := parseJSONAny(body)
	if err != nil {
		return nil, errors.New("教务响应不是有效 JSON，可能被 WAF 拦截")
	}
	obj := asObj(root)
	if obj == nil {
		return nil, errors.New("课表响应格式异常")
	}
	kbList := jArray(obj, "kbList", "kbList2")
	sjkList := jArray(obj, "sjkList")
	if kbList == nil && sjkList == nil {
		hint := CleanText(jText(obj, "message", "msg", "error", "content"))
		if hint == "" {
			hint = "课表接口未返回课程列表（可能需先完成评教或教务暂未开放）"
		}
		return nil, errors.New(hint)
	}
	seen := make(map[string]struct{})
	out := make([]domain.Course, 0)
	for _, list := range [][]any{kbList, sjkList} {
		for _, c := range parseCoursesArray(list, xnm, xqm) {
			if _, dup := seen[c.ID]; dup {
				continue
			}
			seen[c.ID] = struct{}{}
			out = append(out, c)
		}
	}
	if len(out) == 0 && jChild(obj, "xsxx") == nil {
		return nil, errors.New("课表接口返回空数据（缺少学生信息）")
	}
	return out, nil
}

func parseCoursesArray(arr []any, xnm, xqm string) []domain.Course {
	var out []domain.Course
	for _, el := range arr {
		item := asObj(el)
		if item == nil {
			continue
		}
		day := jInt(item, "xqj")
		if day < 1 || day > 7 {
			continue
		}
		secMatches := digitsRe.FindAllString(jText(item, "jcs"), -1)
		if len(secMatches) == 0 {
			continue
		}
		start, end := 99, 0
		for _, sm := range secMatches {
			n, err := strconv.Atoi(sm)
			if err != nil {
				continue
			}
			if n < start {
				start = n
			}
			if n > end {
				end = n
			}
		}
		if end == 0 {
			continue
		}
		weeksText := jText(item, "zcd", "zcmc")
		mask := WeekMask(weeksText)
		if mask == 0 {
			continue
		}
		if weeksText == "" {
			weeksText = "全学期"
		}
		start = max(1, min(11, start))
		end = max(1, min(11, end))

		code := jText(item, "kch")
		id := fmt.Sprintf("%s|%s|%s|%d|%d|%d|%s", xnm, xqm, code, day, start, end, weeksText)
		out = append(out, domain.Course{
			ID:           id,
			Name:         CleanText(jText(item, "kcmc")),
			Code:         code,
			DayOfWeek:    day,
			StartSection: start,
			EndSection:   end,
			WeekMask:     mask,
			WeeksText:    weeksText,
			Room:         CleanText(jText(item, "cdmc", "jscdmc")),
			Campus:       CleanText(jText(item, "xqmc")),
			Teacher:      CleanText(jText(item, "xm", "jsmc")),
			Credit:       jText(item, "xf"),
			Category:     jText(item, "kcxz", "kclx"),
			ExamMode:     jText(item, "khfsmc"),
			ClassName:    jText(item, "jxbmc"),
			XNM:          xnm,
			XQM:          xqm,
		})
	}
	return out
}

func parseGradesJSON(body string, requested domain.Term) ([]domain.Grade, error) {
	root, err := parseJSONAny(body)
	if err != nil {
		return nil, errors.New("教务响应不是有效 JSON")
	}
	arr := extractArray(root)
	type gradeCandidate struct {
		grade      domain.Grade
		examNature string
	}
	indexByID := make(map[string]int)
	candidates := make([]gradeCandidate, 0, len(arr))
	for _, el := range arr {
		item := asObj(el)
		if item == nil {
			continue
		}
		name := CleanText(jText(item, "kcmc", "kcmcDisplay"))
		if name == "" {
			continue
		}
		term, ok := termOf(item, jText(item, "xnmmc"), jText(item, "xqmmc"))
		if !ok {
			term = requested
		}
		if term != requested {
			continue
		}
		code := jText(item, "kch")
		score := jText(item, "cj", "zzcj", "bfzcj", "score", "zcj")
		if score == "" {
			score = "未出"
		}
		credit, hasCredit := jDouble(item, "xf", "credit")
		if !hasCredit || credit < 0 {
			credit = 0
		}
		gpa, hasGPA := jDouble(item, "jd", "xfjd", "cjjd")
		if !hasGPA {
			gpa = -1
		}
		gpa = normalizeGradeGPA(score, gpa)
		scoreVal := extractNumericScore(score)
		idKey := code
		if idKey == "" {
			idKey = name
		}
		id := fmt.Sprintf("%s|%s|%s|%s", term.XNM, term.XQM, idKey, name)
		cand := gradeCandidate{
			grade: domain.Grade{
				ID:         id,
				Name:       name,
				Code:       code,
				Score:      score,
				ScoreValue: scoreVal,
				GPA:        gpa,
				Credit:     credit,
				CourseType: jText(item, "kcxzmc", "kcxz", "kclx"),
				ExamMode:   jText(item, "khfsmc", "ksfsmc"),
				XNM:        term.XNM,
				XQM:        term.XQM,
				JxbID:      jText(item, "jxb_id"),
				XhID:       jText(item, "xh_id"),
			},
			examNature: jText(item, "ksxz", "ksxzmc"),
		}
		if idx, exists := indexByID[id]; !exists {
			indexByID[id] = len(candidates)
			candidates = append(candidates, cand)
		} else {
			cur := candidates[idx]
			if isBetterGradeCandidate(cand.grade, cand.examNature, cur.grade, cur.examNature) {
				candidates[idx] = gradeCandidate{
					grade:      fillMissingGradeMeta(cand.grade, cur.grade),
					examNature: cand.examNature,
				}
			} else {
				candidates[idx] = gradeCandidate{
					grade:      fillMissingGradeMeta(cur.grade, cand.grade),
					examNature: cur.examNature,
				}
			}
		}
	}
	out := make([]domain.Grade, len(candidates))
	for i, c := range candidates {
		out[i] = c.grade
	}
	return out, nil
}

// IsPendingGradeScore reports whether a score string represents an unfinalized / deferred /
// exempt placeholder (e.g. 缓考, 未出, 免修) that must not be treated as a real 0.00 GPA fail.
func IsPendingGradeScore(score string) bool {
	s := strings.TrimSpace(score)
	if s == "" || s == "未出" || s == "—" || s == "-" {
		return true
	}
	return strings.Contains(s, "缓考") ||
		strings.Contains(s, "暂缓") ||
		strings.Contains(s, "待定") ||
		strings.Contains(s, "未录") ||
		strings.Contains(s, "免修") ||
		strings.Contains(s, "免听") ||
		strings.Contains(s, "免考")
}

func normalizeGradeGPA(score string, rawGPA float64) float64 {
	if IsPendingGradeScore(score) && rawGPA <= 0 {
		return -1
	}
	return rawGPA
}

// EffectiveGradeGPA returns the grade's GPA for display and weighted-GPA aggregation,
// treating cached pending/deferred scores with 0.00 GPA as excluded (-1).
func EffectiveGradeGPA(g domain.Grade) float64 {
	return normalizeGradeGPA(g.Score, g.GPA)
}

// WeightedGPA computes the credit-weighted GPA across grades with a valid effective GPA.
// ok is false when no grade contributes a GPA.
func WeightedGPA(grades []domain.Grade) (gpa float64, ok bool) {
	var sum, credits float64
	for _, g := range grades {
		eg := EffectiveGradeGPA(g)
		if eg >= 0 && g.Credit > 0 {
			credits += g.Credit
			sum += eg * g.Credit
		}
	}
	if credits <= 0 {
		return 0, false
	}
	return sum / credits, true
}

func gradeTextRank(raw string) int {
	s := strings.TrimSpace(raw)
	upper := strings.ToUpper(s)
	switch {
	case s == "" || IsPendingGradeScore(s):
		return -1
	case strings.Contains(s, "不及格") || strings.Contains(s, "不合格") || strings.Contains(s, "不通过") ||
		strings.Contains(s, "未通过") || strings.Contains(s, "缺考") || strings.Contains(s, "旷考") ||
		strings.Contains(s, "违纪") || strings.Contains(s, "作弊") || strings.Contains(s, "取消") ||
		upper == "F" || upper == "NP":
		return 0
	case strings.Contains(s, "优秀") || s == "优" || upper == "A+" || upper == "A" || upper == "A-":
		return 5
	case strings.Contains(s, "良好") || s == "良" || upper == "B+" || upper == "B" || upper == "B-":
		return 4
	case strings.Contains(s, "中等") || s == "中" || upper == "C+" || upper == "C" || upper == "C-":
		return 3
	case strings.Contains(s, "及格") || strings.Contains(s, "合格") || strings.Contains(s, "通过") ||
		upper == "D+" || upper == "D" || upper == "P":
		return 2
	default:
		return 1
	}
}

func isPassingGrade(g domain.Grade) bool {
	return g.GPA > 0 || g.ScoreValue >= 60 || gradeTextRank(g.Score) >= 2
}

func isRetakeOrDeferredNature(ksxz string) bool {
	s := strings.TrimSpace(ksxz)
	return strings.Contains(s, "缓考") || strings.Contains(s, "补考") ||
		strings.Contains(s, "重修") || strings.Contains(s, "清考")
}

func isBetterGradeCandidate(cand domain.Grade, candNature string, cur domain.Grade, curNature string) bool {
	candPending := IsPendingGradeScore(cand.Score)
	curPending := IsPendingGradeScore(cur.Score)
	if candPending != curPending {
		return !candPending
	}

	candPassing := isPassingGrade(cand)
	curPassing := isPassingGrade(cur)
	if candPassing != curPassing {
		return candPassing
	}

	if cand.GPA >= 0 && cur.GPA >= 0 && cand.GPA != cur.GPA {
		return cand.GPA > cur.GPA
	}
	if cand.ScoreValue != cur.ScoreValue {
		return cand.ScoreValue > cur.ScoreValue
	}
	candRank := gradeTextRank(cand.Score)
	curRank := gradeTextRank(cur.Score)
	if candRank != curRank {
		return candRank > curRank
	}

	candFollowUp := isRetakeOrDeferredNature(candNature)
	curFollowUp := isRetakeOrDeferredNature(curNature)
	if candFollowUp != curFollowUp {
		return candFollowUp
	}

	return false
}

func fillMissingGradeMeta(primary, fallback domain.Grade) domain.Grade {
	if primary.Credit <= 0 {
		primary.Credit = fallback.Credit
	}
	if primary.CourseType == "" {
		primary.CourseType = fallback.CourseType
	}
	if primary.ExamMode == "" {
		primary.ExamMode = fallback.ExamMode
	}
	if primary.JxbID == "" {
		primary.JxbID = fallback.JxbID
	}
	if primary.XhID == "" {
		primary.XhID = fallback.XhID
	}
	return primary
}

func parseGradeDetailHTML(htmlBody string) []domain.GradeDetailItem {
	doc := parseHTML(htmlBody)
	seen := make(map[string]struct{})
	var out []domain.GradeDetailItem
	for _, tr := range doc.findAll(func(n *htmlNode) bool { return n.Tag == "tr" }) {
		tds := tr.findAll(func(n *htmlNode) bool { return n.Tag == "td" })
		if len(tds) < 3 {
			continue
		}
		c0 := CleanText(tds[0].text())
		c1 := CleanText(tds[1].text())
		c2 := CleanText(tds[2].text())
		if !strings.Contains(c1, "%") {
			continue
		}
		name := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(c0, "【", ""), "】", ""))
		if name == "" {
			continue
		}
		item := domain.GradeDetailItem{
			Name:  name,
			Ratio: strings.ReplaceAll(c1, " ", ""),
			Score: c2,
		}
		k := item.Name + "|" + item.Ratio + "|" + item.Score
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, item)
	}
	return out
}

func parseExamsJSON(body string, requested domain.Term) ([]domain.Exam, error) {
	root, err := parseJSONAny(body)
	if err != nil {
		return nil, errors.New("教务响应不是有效 JSON")
	}
	arr := extractArray(root)
	seen := make(map[string]struct{})
	out := make([]domain.Exam, 0, len(arr))
	for _, el := range arr {
		item := asObj(el)
		if item == nil {
			continue
		}
		name := CleanText(jText(item, "kcmc"))
		if name == "" {
			continue
		}
		yearName := jText(item, "xnmc")
		if yearName == "" {
			yearName = jText(item, "xnmmc")
		}
		term, ok := termOf(item, yearName, jText(item, "xqmmc"))
		if !ok {
			term = requested
		}
		if term != requested {
			continue
		}
		timeText := CleanText(jText(item, "kssj", "ksrq", "kssjc"))
		ts := parseExamTimestamp(timeText)
		if timeText == "" {
			timeText = "时间待定"
		}
		room := cleanExamField(jText(item, "cdmc"))
		campus := cleanExamField(jText(item, "cdxqmc", "xqmc"))
		loc := joinDistinctNonEmpty(room, campus)
		examType := CleanText(jText(item, "ksmc", "ksfs"))
		id := fmt.Sprintf("%s|%s|%s|%s|%s", term.XNM, term.XQM, name, timeText, jText(item, "ksmc"))
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, domain.Exam{
			ID:        id,
			Name:      name,
			TimeText:  timeText,
			Timestamp: ts,
			Location:  loc,
			Seat:      cleanExamField(jText(item, "zwh", "zwxh", "zwh1")),
			ExamType:  examType,
			XNM:       term.XNM,
			XQM:       term.XQM,
		})
	}
	return out, nil
}

func termOf(item jsonObj, yearName, semName string) (domain.Term, bool) {
	y := jText(item, "xnm")
	s := jText(item, "xqm")
	if year4Re.MatchString(y) && len(y) == 4 && (s == "3" || s == "12" || s == "16") {
		return domain.Term{XNM: y, XQM: s}, true
	}
	return NormalizeTerm(yearName, semName)
}

// NormalizeTerm parses strings like ("2025-2026", "1") into Term{XNM: "2025", XQM: "3"}.
func NormalizeTerm(yearName, semName string) (domain.Term, bool) {
	y := year4Re.FindString(yearName)
	if y == "" {
		return domain.Term{}, false
	}
	name := strings.TrimSpace(semName)
	var sem string
	switch {
	case name == "12" || name == "2" || strings.Contains(name, "二"):
		sem = "12"
	case name == "3" || name == "1" || strings.Contains(name, "一"):
		sem = "3"
	case strings.Contains(name, "2"):
		sem = "12"
	case strings.Contains(name, "1"):
		sem = "3"
	default:
		return domain.Term{}, false
	}
	return domain.Term{XNM: y, XQM: sem}, true
}

func parseExamTimestamp(raw string) int64 {
	for _, re := range examTimeRes {
		m := re.FindStringSubmatch(raw)
		if len(m) < 6 {
			continue
		}
		y, e1 := strconv.Atoi(m[1])
		mo, e2 := strconv.Atoi(m[2])
		d, e3 := strconv.Atoi(m[3])
		h, e4 := strconv.Atoi(m[4])
		mi, e5 := strconv.Atoi(m[5])
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil {
			continue
		}
		return time.Date(y, time.Month(mo), d, h, mi, 0, 0, time.Local).UnixMilli()
	}
	return 0
}

func extractNumericScore(raw string) float64 {
	var sb strings.Builder
	for _, r := range raw {
		if (r >= '0' && r <= '9') || r == '.' {
			sb.WriteRune(r)
		}
	}
	if sb.Len() == 0 {
		return -1
	}
	v, err := strconv.ParseFloat(sb.String(), 64)
	if err != nil {
		return -1
	}
	return v
}

func cleanExamField(raw string) string {
	t := CleanText(raw)
	if IsExamUnreleased(t) {
		return ""
	}
	return t
}

func joinDistinctNonEmpty(parts ...string) string {
	seen := make(map[string]struct{})
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, dup := seen[p]; dup {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return strings.Join(out, " ")
}
