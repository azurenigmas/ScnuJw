package jwxt

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/session"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

func (a *API) evalReferer() string {
	return a.base + "/xspjgl/xspj_cxXspjIndex.html?doType=details&gnmkdm=N401605&layout=default"
}

// FetchEvalCourses fetches all teaching-evaluation course rows (up to 20 pages).
func (a *API) FetchEvalCourses(ctx context.Context) ([]domain.EvalCourse, error) {
	ep := a.base + "/xspjgl/xspj_cxXspjIndex.html?doType=query&gnmkdm=N401605"
	seen := make(map[string]struct{})
	var out []domain.EvalCourse
	totalPage := 1
	for page := 1; page <= totalPage && page <= 20; page++ {
		form := url.Values{}
		form.Set("queryModel.showCount", "15")
		form.Set("queryModel.currentPage", strconv.Itoa(page))
		form.Set("nd", strconv.FormatInt(time.Now().UnixMilli(), 10))
		code, body, err := a.evalPost(ctx, ep, form, true)
		if err != nil {
			return nil, err
		}
		jsonBody, err := requireEvalJSON(code, body, "评价列表加载失败")
		if err != nil {
			return nil, err
		}
		root, err := parseJSONAny(jsonBody)
		if err != nil {
			return nil, errors.New("教务响应不是有效 JSON")
		}
		obj := asObj(root)
		if obj == nil {
			break
		}
		tp := jInt(obj, "totalPage")
		if tp > 1 {
			totalPage = tp
		}
		items := jArray(obj, "items")
		if len(items) == 0 {
			break
		}
		for _, el := range items {
			c, ok := parseEvalCourse(el)
			if !ok {
				continue
			}
			k := c.Key()
			if _, dup := seen[k]; dup {
				continue
			}
			seen[k] = struct{}{}
			out = append(out, c)
		}
	}
	return out, nil
}

func parseEvalCourse(el any) (domain.EvalCourse, bool) {
	item := asObj(el)
	if item == nil {
		return domain.EvalCourse{}, false
	}
	jxbID := jText(item, "jxb_id")
	if jxbID == "" {
		return domain.EvalCourse{}, false
	}
	return domain.EvalCourse{
		JxbID:      jxbID,
		KchID:      jText(item, "kch_id"),
		JghID:      jText(item, "jgh_id"),
		Xsdm:       jText(item, "xsdm"),
		Tjzt:       jText(item, "tjzt"),
		StatusText: jText(item, "tjztmc"),
		Teacher:    jText(item, "jzgmc"),
		CourseName: jText(item, "kcmc"),
		ClassName:  jText(item, "jxbmc"),
		Xsmc:       jText(item, "xsmc"),
		PjmbmcbID:  jText(item, "pjmbmcb_id"),
		Sfcjlrjs:   jText(item, "sfcjlrjs"),
	}, true
}

// FetchEvalStats fetches saved / submitted / pending counts.
func (a *API) FetchEvalStats(ctx context.Context) (*domain.EvalStats, error) {
	ep := a.base + "/xspjgl/xspj_cxXspjqk.html"
	code, body, err := a.evalPost(ctx, ep, url.Values{}, true)
	if err != nil {
		return nil, err
	}
	jsonBody, err := requireEvalJSON(code, body, "评价统计加载失败")
	if err != nil {
		return nil, err
	}
	root, err := parseJSONAny(jsonBody)
	if err != nil {
		return nil, errors.New("教务响应不是有效 JSON")
	}
	obj := asObj(root)
	if obj == nil {
		return nil, errors.New("评价统计格式异常")
	}
	return &domain.EvalStats{
		Saved:     jInt(obj, "bcgs"),
		Submitted: jInt(obj, "tjgs"),
		Pending:   jInt(obj, "wpgs"),
	}, nil
}

// FetchEvalForm loads and parses the evaluation form HTML for a course.
func (a *API) FetchEvalForm(ctx context.Context, course domain.EvalCourse) (*domain.EvalForm, error) {
	ep := a.base + "/xspjgl/xspj_cxXspjDisplay.html?gnmkdm=N401605"
	form := url.Values{}
	form.Set("jxb_id", course.JxbID)
	form.Set("kch_id", course.KchID)
	form.Set("xsdm", course.Xsdm)
	form.Set("jgh_id", course.JghID)
	form.Set("tjzt", course.Tjzt)
	form.Set("pjmbmcb_id", course.PjmbmcbID)
	form.Set("sfcjlrjs", course.Sfcjlrjs)

	code, htmlBody, err := a.evalPost(ctx, ep, form, false)
	if err != nil {
		return nil, err
	}
	if code < 200 || code >= 300 {
		return nil, fmt.Errorf("评价表加载失败 HTTP %d", code)
	}
	if strings.TrimSpace(htmlBody) == "" {
		return nil, errors.New("评价表为空")
	}
	if evalLooksLikeLogin(htmlBody) {
		return nil, &session.SessionExpiredError{Message: "教务会话已失效，请重新登录", RequiresUserAction: true}
	}
	f := parseEvalFormHTML(htmlBody)
	return &f, nil
}

// SaveEvalForm saves a draft evaluation (tjzt=0) using the Selected field on each indicator and form.Comment.
func (a *API) SaveEvalForm(ctx context.Context, course domain.EvalCourse, form domain.EvalForm) (bool, string, error) {
	return a.writeEvalForm(ctx, a.base+"/xspjgl/xspj_bcXspj.html?gnmkdm=N401605", course, form, false)
}

// SubmitEvalForm submits an evaluation (tjzt=1, irreversible).
func (a *API) SubmitEvalForm(ctx context.Context, course domain.EvalCourse, form domain.EvalForm) (bool, string, error) {
	return a.writeEvalForm(ctx, a.base+"/xspjgl/xspj_tjXspj.html?gnmkdm=N401605", course, form, true)
}

func (a *API) writeEvalForm(ctx context.Context, ep string, course domain.EvalCourse, form domain.EvalForm, submit bool) (bool, string, error) {
	vals := buildEvalFields(course, form, submit)
	if vals == nil {
		return false, "请至少完成一项评分", nil
	}
	code, body, err := a.evalPost(ctx, ep, vals, true)
	if err != nil {
		return false, "", err
	}
	if code >= 200 && code < 300 && evalLooksLikeLogin(body) {
		return false, "教务会话已失效，请重新登录", nil
	}
	ok, msg := judgeEvalResponse(code, body)
	return ok, msg, nil
}

func (a *API) evalPost(ctx context.Context, ep string, form url.Values, acceptJSON bool) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Origin", a.base)
	req.Header.Set("Referer", a.evalReferer())
	if acceptJSON {
		req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	} else {
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	}
	resp, err := a.session.BusinessClient().Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, "", err
	}
	return resp.StatusCode, string(b), nil
}

func requireEvalJSON(code int, body, fallback string) (string, error) {
	if code < 200 || code >= 300 {
		return "", fmt.Errorf("%s HTTP %d", fallback, code)
	}
	if strings.TrimSpace(body) == "" {
		return "", errors.New(fallback + "：空响应")
	}
	if strings.HasPrefix(strings.TrimSpace(body), "<") {
		if evalLooksLikeLogin(body) {
			return "", &session.SessionExpiredError{Message: "教务会话已失效，请重新登录", RequiresUserAction: true}
		}
		return "", errors.New("评价尚未开放")
	}
	return body, nil
}

func evalLooksLikeLogin(body string) bool {
	return looksLikeLogin(body) || strings.Contains(body, "统一身份认证") || strings.Contains(body, "用户登录")
}

// ---------------------------------------------------------------- Pure Functions

func parseEvalFormHTML(htmlBody string) domain.EvalForm {
	doc := parseHTML(htmlBody)
	panel := doc.findFirst(func(n *htmlNode) bool { return n.Tag == "div" && n.hasClass("panel-pjdx") })
	pjmbmcbID := panel.attr("data-pjmbmcb_id")
	if pjmbmcbID == "" {
		if inp := doc.findFirst(func(n *htmlNode) bool { return n.Tag == "input" && n.attr("name") == "pjmbmcb_id" }); inp != nil {
			pjmbmcbID = inp.attr("value")
		}
	}
	globalPfdjdmbID := ""
	if inp := doc.findFirst(func(n *htmlNode) bool { return n.Tag == "input" && n.attr("name") == "pfdjdmb_id" }); inp != nil {
		globalPfdjdmbID = inp.attr("value")
	}
	parentID := ""
	if tbl := doc.findFirst(func(n *htmlNode) bool { return n.Tag == "table" && n.hasClass("table-xspj") }); tbl != nil {
		parentID = tbl.attr("data-pjzbxm_id")
	}

	var indicators []domain.EvalIndicator
	for _, tr := range doc.findAll(func(n *htmlNode) bool { return n.Tag == "tr" && n.hasClass("tr-xspj") }) {
		id := tr.attr("data-pjzbxm_id")
		if id == "" {
			continue
		}
		title := ""
		for _, cell := range tr.findAll(func(n *htmlNode) bool { return n.Tag == "td" || n.Tag == "th" }) {
			hasRadio := cell.findFirst(func(n *htmlNode) bool { return n.Tag == "input" && n.attr("type") == "radio" }) != nil
			if !hasRadio {
				title = cell.text()
				break
			}
		}
		if title == "" {
			continue
		}
		radios := tr.findAll(func(n *htmlNode) bool { return n.Tag == "input" && n.attr("type") == "radio" })
		seenOpt := make(map[string]struct{})
		var opts []domain.EvalOption
		selected := ""
		for _, r := range radios {
			optID := radioOptionID(r)
			if optID == "" {
				continue
			}
			if r.hasAttr("checked") && selected == "" {
				selected = optID
			}
			if _, dup := seenOpt[optID]; dup {
				continue
			}
			seenOpt[optID] = struct{}{}
			opts = append(opts, domain.EvalOption{ID: optID, Label: radioOptionLabel(r)})
		}
		pfdj := tr.attr("data-pfdjdmb_id")
		if pfdj == "" {
			pfdj = globalPfdjdmbID
		}
		zsmb := tr.attr("data-zsmbmcb_id")
		if zsmb == "" {
			zsmb = pjmbmcbID
		}
		indicators = append(indicators, domain.EvalIndicator{
			Title:     title,
			PjzbxmID:  id,
			PfdjdmbID: pfdj,
			ZsmbmcbID: zsmb,
			Required:  tr.attr("data-sfbt") == "1",
			Options:   opts,
			Selected:  selected,
		})
	}

	comment := ""
	ta := doc.findFirst(func(n *htmlNode) bool { return n.Tag == "textarea" && n.attr("name") == "py" })
	if ta == nil {
		ta = doc.findFirst(func(n *htmlNode) bool { return n.Tag == "textarea" && n.hasClass("py") })
	}
	if ta == nil {
		ta = doc.findFirst(func(n *htmlNode) bool { return n.Tag == "textarea" })
	}
	if ta != nil {
		comment = strings.TrimSpace(ta.text())
	} else if pyDiv := doc.findFirst(func(n *htmlNode) bool { return n.attr("id") == "pyDiv" }); pyDiv != nil {
		comment = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(pyDiv.text(), "评语："), "评语:"))
	}

	courseInfo := ""
	for _, div := range doc.findAll(func(n *htmlNode) bool { return n.Tag == "div" && n.hasClass("col-sm-8") }) {
		if t := div.text(); strings.Contains(t, "当前评价课程为") {
			courseInfo = t
			break
		}
	}

	return domain.EvalForm{
		XspfbID:        panel.attr("data-xspfb_id"),
		Pjmbmc:         panel.attr("data-pjmbmc"),
		PjmbmcbID:      pjmbmcbID,
		ParentPjzbxmID: parentID,
		Indicators:     indicators,
		Comment:        comment,
		CourseInfo:     courseInfo,
	}
}

func radioOptionID(r *htmlNode) string {
	if v := r.attr("data-pfdjdmxmb_id"); v != "" {
		return v
	}
	if v := r.attr("data-value"); v != "" {
		return v
	}
	return r.attr("value")
}

func radioOptionLabel(r *htmlNode) string {
	if r.Parent == nil {
		return r.attr("value")
	}
	if sp := r.Parent.findFirst(func(n *htmlNode) bool { return n.Tag == "span" }); sp != nil {
		if t := sp.text(); t != "" {
			return t
		}
	}
	return r.Parent.text()
}

func buildEvalFields(course domain.EvalCourse, form domain.EvalForm, submit bool) url.Values {
	if form.ParentPjzbxmID == "" {
		return nil
	}
	type ratedItem struct {
		ind domain.EvalIndicator
		opt string
	}
	var rated []ratedItem
	for _, ind := range form.Indicators {
		if strings.TrimSpace(ind.Selected) != "" {
			rated = append(rated, ratedItem{ind: ind, opt: ind.Selected})
		}
	}
	if len(rated) == 0 {
		return nil
	}
	state := "0"
	if submit {
		state = "1"
	}
	pjmbmcb := form.PjmbmcbID
	if pjmbmcb == "" {
		pjmbmcb = course.PjmbmcbID
	}
	m := "modelList[0]"
	vals := url.Values{}
	vals.Add("ztpjbl", "100")
	vals.Add("jszdpjbl", "0")
	vals.Add("xykzpjbl", "0")
	vals.Add("jxb_id", course.JxbID)
	vals.Add("kch_id", course.KchID)
	vals.Add("jgh_id", course.JghID)
	vals.Add("xsdm", course.Xsdm)
	vals.Add("sfcjlrjs", course.Sfcjlrjs)
	vals.Add("tjzt", state)
	vals.Add(m+".pjmbmcb_id", pjmbmcb)
	vals.Add(m+".pjmbmc", form.Pjmbmc)
	vals.Add(m+".pjdxdm", "01")
	vals.Add(m+".fxzgf", "")
	vals.Add(m+".py", form.Comment)
	vals.Add(m+".xspfb_id", form.XspfbID)
	vals.Add(m+".pjzt", state)
	vals.Add(m+".xspjList[0].pjzbxm_id", form.ParentPjzbxmID)
	for k, item := range rated {
		p := fmt.Sprintf("%s.xspjList[0].childXspjList[%d]", m, k)
		vals.Add(p+".pjzbxm_id", item.ind.PjzbxmID)
		vals.Add(p+".pfdjdmxmb_id", item.opt)
		vals.Add(p+".pfdjdmb_id", item.ind.PfdjdmbID)
		vals.Add(p+".zsmbmcb_id", item.ind.ZsmbmcbID)
	}
	return vals
}

func judgeEvalResponse(code int, body string) (bool, string) {
	if code < 200 || code >= 300 {
		return false, fmt.Sprintf("请求失败(%d)", code)
	}
	text := strings.TrimSpace(body)
	if text == "" {
		return true, ""
	}
	if parsed, err := parseJSONAny(text); err == nil {
		if obj := asObj(parsed); obj != nil {
			flag := jText(obj, "flag")
			msg := jText(obj, "msg")
			if flag == "1" {
				return true, msg
			}
			if msg == "" {
				msg = "操作失败"
			}
			return false, msg
		}
		if s, ok := parsed.(string); ok {
			text = s
		}
	}
	for _, bad := range []string{"未成功", "不成功", "失败", "错误", "异常", "请完成"} {
		if strings.Contains(text, bad) {
			return false, truncateRunes(text, 80)
		}
	}
	if strings.Contains(text, "成功") {
		return true, text
	}
	return false, truncateRunes(text, 80)
}

func truncateRunes(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen])
}
