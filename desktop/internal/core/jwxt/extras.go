package jwxt

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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

const statusPassed = "已修"

var (
	topModules = []string{"通识", "大类", "专业", "实践"}
	logicMap   = map[string]string{"0": "或者", "1": "并且", "2": "或者", "3": "或者", "4": "或者"}
	statusMap  = map[string]string{"1": "在修", "2": "未过", "3": "未修", "4": statusPassed, "21": statusPassed}

	actionDiscoverRe = regexp.MustCompile(`['"]((?:\.\./|/)?[A-Za-z]+/[A-Za-z]+_cx[A-Za-z0-9]*\.html(?:\?[^'"\s<>]*)?)['"]`)
	treeTitleRe      = regexp.MustCompile(`<p class='title1' id='p([0-9A-Za-z_]+)'\s*(?:yxxf='([0-9.]*)')?\s*yqzdxf='([0-9.]*)'\s*sftg='([^']*)'>(?:"\s*\+\s*")?([^&"<]+)`)
	treeParentRe     = regexp.MustCompile(`<li id='li([0-9A-Za-z_]+)' class='[^']*' fxfyqjd_id='([^']*)'(?: xfyqzjdgx='([^']*)')?`)
	treeFlagRe       = regexp.MustCompile(`xfyqjd_id='([0-9A-Za-z_]+)'\s*jdkcsx='([^']*)'\s*leaf='[^']*'\s*sfmjd='([^']*)'`)
	msgFlagRe        = regexp.MustCompile(`flag\s*[=:]\s*['"]?(\d+)`)
	msgPrefixRe      = regexp.MustCompile(`^([^:：]{2,10})[:：]`)
	brRe             = regexp.MustCompile(`(?i)<br\s*/?>`)
	gpaRe            = regexp.MustCompile(`(?:GPA|平均学分绩点)\D{0,8}?(\d+(?:\.\d+)?)`)
	statTimeRe       = regexp.MustCompile(`统计时间\s*[:：]?\s*(\d{4}[-/]\d{1,2}[-/]\d{1,2}(?:\s+\d{1,2}:\d{2}(?::\d{2})?)?)`)
)

// AcademicSnapshot holds one fetch of academic overview and curriculum progress tree.
type AcademicSnapshot struct {
	Overview  domain.AcademicOverview
	Nodes     []domain.CurriculumNode
	Courses   []domain.CurriculumCourse
	TreeError string
}

// MessageBatch holds unread messages and optionally read messages (ReadOK=false preserves old read rows).
type MessageBatch struct {
	Unread []domain.JwxtMessage
	Read   []domain.JwxtMessage
	ReadOK bool
}

// EvaluationStatus is a read-only summary from probing the evaluation page.
type EvaluationStatus struct {
	Open      bool
	Pending   int
	Saved     int
	Submitted int
}

// ---------------------------------------------------------------- Second Class Grades

func (a *API) FetchSecondClassGrades(ctx context.Context) ([]domain.SecondClassGrade, error) {
	page := a.base + "/cjcx/cjcx_cxFzskXscj.html?gnmkdm=N305012&layout=default"
	htmlBody, _ := a.getRaw(ctx, a.session.BusinessClient(), page)

	endpoints := dedupStrings(append(
		filterStrings(a.discoverActions(htmlBody), func(s string) bool {
			ls := strings.ToLower(s)
			return strings.Contains(ls, "cjcx_cx") && strings.Contains(ls, "dotype=query")
		}),
		a.base+"/cjcx/cjcx_cxFzskXscj.html?doType=query&gnmkdm=N305012",
	))

	var lastErr error
	for _, ep := range endpoints {
		body, err := a.postFormJSON(ctx, a.session.BusinessClient(), ep, jqGridForm([]kvPair{{"xnm", ""}, {"xqm", ""}}, 200), page)
		if err != nil {
			lastErr = err
			continue
		}
		items, err := parseSecondClassJSON(body)
		if err != nil {
			lastErr = err
			continue
		}
		return items, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("第二类课成绩查询失败")
}

func parseSecondClassJSON(body string) ([]domain.SecondClassGrade, error) {
	root, err := parseJSONAny(body)
	if err != nil {
		return nil, errors.New("教务响应不是有效 JSON")
	}
	arr := extractArray(root)
	seen := make(map[string]struct{})
	var out []domain.SecondClassGrade
	for _, el := range arr {
		item := asObj(el)
		if item == nil {
			continue
		}
		name := CleanText(jText(item, "kcmc", "kcmcDisplay"))
		if name == "" {
			continue
		}
		yearName := jText(item, "xnmmc", "xnmc", "xn")
		semName := jText(item, "xqmmc", "xqmc", "xq")
		term, _ := termOf(item, yearName, semName)
		code := jText(item, "kch", "kcdm")
		className := CleanText(jText(item, "jxbmc", "jxb"))
		idKey := code
		if idKey == "" {
			idKey = name
		}
		id := fmt.Sprintf("%s|%s|%s|%s|%s", term.XNM, term.XQM, idKey, className, name)
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		score := CleanText(jText(item, "cj", "zcj", "bfzcj", "cjmc"))
		if score == "" {
			score = "未出"
		}
		out = append(out, domain.SecondClassGrade{
			ID:        id,
			XNM:       term.XNM,
			XQM:       term.XQM,
			TermText:  joinDistinctNonEmpty(yearName, semName),
			Code:      code,
			Name:      name,
			ClassName: className,
			Teacher:   CleanText(jText(item, "jsxm", "xm", "jsmc", "rkjs")),
			College:   CleanText(jText(item, "kkbmmc", "kkxy", "kkbm")),
			Hours:     jText(item, "xs", "zxs", "xss"),
			Score:     score,
			Remark:    CleanText(jText(item, "cjbz", "bz", "cjbzmc")),
			Category:  CleanText(jText(item, "kclbmc", "kcxzmc", "kclb")),
			Belonging: CleanText(jText(item, "kcgsmc", "kcgs")),
		})
	}
	return out, nil
}

// ---------------------------------------------------------------- Academic Overview & Curriculum Tree

type rawTreeNode struct {
	node        domain.CurriculumNode
	leaf        bool
	planCourses bool
}

func (a *API) FetchAcademic(ctx context.Context) (*AcademicSnapshot, error) {
	page := a.base + "/xsxy/xsxyqk_cxXsxyqkIndex.html?gnmkdm=N105515&layout=default"
	htmlBody, err := a.getRaw(ctx, a.session.SlowClient(), page)
	if err != nil {
		return nil, err
	}
	if looksLikeLogin(htmlBody) {
		return nil, &session.SessionExpiredError{Message: "教务会话已失效，请重新登录", RequiresUserAction: true}
	}

	doc := parseHTML(htmlBody)
	if errNode := doc.findFirst(func(n *htmlNode) bool { return n.hasClass("error_title") }); errNode != nil {
		if msg := errNode.text(); msg != "" {
			return nil, fmt.Errorf("教务系统当前未开放学业情况查询（%s）", msg)
		}
	}
	xhID := ""
	if inp := doc.findFirst(func(n *htmlNode) bool { return n.Tag == "input" && n.attr("id") == "xh_id" }); inp != nil {
		xhID = inp.attr("value")
	}

	var treeErr string
	rawNodes := parseTreeNodes(htmlBody)
	var courses []domain.CurriculumCourse
	if len(rawNodes) > 0 && xhID != "" {
		var leaves []rawTreeNode
		for _, rn := range rawNodes {
			if rn.leaf {
				leaves = append(leaves, rn)
			}
		}
		var fetchErr error
		courses, fetchErr = a.fetchLeafCourses(ctx, leaves, xhID, page)
		if fetchErr != nil {
			treeErr = "课程明细未取到：" + fetchErr.Error()
		}
	}

	byNode := make(map[string][]domain.CurriculumCourse)
	for _, c := range courses {
		byNode[c.NodeID] = append(byNode[c.NodeID], c)
	}
	nodes := make([]domain.CurriculumNode, 0, len(rawNodes))
	for _, rn := range rawNodes {
		list := byNode[rn.node.ID]
		passed := 0
		for _, c := range list {
			if c.Status == statusPassed {
				passed++
			}
		}
		n := rn.node
		n.CourseTotal = len(list)
		n.CoursePassed = passed
		nodes = append(nodes, n)
	}
	nodes = normalizeTree(nodes)
	if len(nodes) == 0 {
		treeErr = "学业接口结构未识别"
	}

	nodeSet := make(map[string]struct{}, len(nodes))
	for _, n := range nodes {
		nodeSet[n.ID] = struct{}{}
	}
	validCourses := make([]domain.CurriculumCourse, 0, len(courses))
	for _, c := range courses {
		if _, ok := nodeSet[c.NodeID]; ok {
			validCourses = append(validCourses, c)
		}
	}

	text := doc.text()
	reqCred, earnedCred := SumTopCredits(nodes)
	gpa := ""
	if m := gpaRe.FindStringSubmatch(text); len(m) >= 2 {
		gpa = m[1]
	}
	statTime := ""
	if m := statTimeRe.FindStringSubmatch(text); len(m) >= 2 {
		statTime = m[1]
	}
	ov := domain.AcademicOverview{
		GPA:              gpa,
		PlannedCount:     extractCount(text, `计划总课程\D{0,4}(\d+)`),
		PassedCount:      extractCountPassed(text),
		FailedCount:      extractCountUnpassed(text),
		NotTakenCount:    extractCount(text, `未修\D{0,4}(\d+)`),
		InProgressCount:  extractCount(text, `在读\D{0,4}(\d+)`),
		ExtraPassedCount: extractCount(text, `计划外已?通过\D{0,4}(\d+)`),
		ExtraFailedCount: extractCount(text, `计划外未通过\D{0,4}(\d+)`),
		StatTime:         statTime,
		RequiredCredits:  reqCred,
		EarnedCredits:    earnedCred,
		FetchedAt:        time.Now().UnixMilli(),
	}
	return &AcademicSnapshot{
		Overview:  ov,
		Nodes:     nodes,
		Courses:   validCourses,
		TreeError: treeErr,
	}, nil
}

// SumTopCredits totals required and earned credits across top-level modules (通识/大类/专业/实践).
func SumTopCredits(nodes []domain.CurriculumNode) (required, earned float64) {
	var modules []domain.CurriculumNode
	for _, n := range nodes {
		if n.Depth <= 1 {
			for _, prefix := range topModules {
				if strings.HasPrefix(n.Name, prefix) {
					modules = append(modules, n)
					break
				}
			}
		}
	}
	if len(modules) == 0 {
		for _, n := range nodes {
			if n.ParentID == "" {
				modules = append(modules, n)
			}
		}
	}
	for _, n := range modules {
		if n.RequiredCredits > 0 {
			required += n.RequiredCredits
		}
		if n.EarnedCredits > 0 {
			earned += n.EarnedCredits
		}
	}
	return required, earned
}

func parseTreeNodes(htmlBody string) []rawTreeNode {
	type titleEntry struct {
		name     string
		required float64
		earned   float64
	}
	order := make([]string, 0)
	titles := make(map[string]titleEntry)
	satisfied := make(map[string]bool)

	for _, m := range treeTitleRe.FindAllStringSubmatch(htmlBody, -1) {
		id := m[1]
		earned := -1.0
		hasEarned := false
		if v, err := strconv.ParseFloat(m[2], 64); err == nil {
			earned = v
			hasEarned = true
		}
		req := -1.0
		if v, err := strconv.ParseFloat(m[3], 64); err == nil {
			req = v
		}
		name := strings.TrimSpace(m[5])
		prev, exists := titles[id]
		if !exists {
			order = append(order, id)
			titles[id] = titleEntry{name: name, required: req, earned: earned}
		} else if prev.earned < 0 && hasEarned {
			titles[id] = titleEntry{name: name, required: req, earned: earned}
		}
		if m[4] == "1" {
			satisfied[id] = true
		} else if _, ok := satisfied[id]; !ok {
			satisfied[id] = false
		}
	}

	type parentInfo struct{ parentID, logicCode string }
	parents := make(map[string]parentInfo)
	for _, m := range treeParentRe.FindAllStringSubmatch(htmlBody, -1) {
		if _, ok := parents[m[1]]; !ok {
			parents[m[1]] = parentInfo{parentID: m[2], logicCode: m[3]}
		}
	}

	type flagInfo struct{ leaf, plan bool }
	flags := make(map[string]flagInfo)
	for _, m := range treeFlagRe.FindAllStringSubmatch(htmlBody, -1) {
		if _, ok := flags[m[1]]; !ok {
			flags[m[1]] = flagInfo{leaf: m[3] == "1", plan: m[2] == "1"}
		}
	}

	out := make([]rawTreeNode, 0, len(order))
	for idx, id := range order {
		t := titles[id]
		pi := parents[id]
		fi, hasFlag := flags[id]
		if !hasFlag {
			fi = flagInfo{leaf: false, plan: true}
		}
		parentID := pi.parentID
		if parentID == id {
			parentID = ""
		}
		missing := -1.0
		if t.required >= 0 {
			e := t.earned
			if e < 0 {
				e = 0
			}
			missing = t.required - e
			if missing < 0 {
				missing = 0
			}
		}
		sat := satisfied[id] || (t.required > 0 && t.earned >= t.required)
		out = append(out, rawTreeNode{
			node: domain.CurriculumNode{
				ID:              id,
				ParentID:        parentID,
				Depth:           0,
				SortIndex:       idx,
				Name:            CleanText(t.name),
				RequiredCredits: t.required,
				EarnedCredits:   t.earned,
				MissingCredits:  missing,
				Logic:           logicMap[pi.logicCode],
				Satisfied:       sat,
			},
			leaf:        fi.leaf,
			planCourses: fi.plan,
		})
	}
	return out
}

func (a *API) fetchLeafCourses(ctx context.Context, leaves []rawTreeNode, xhID, referer string) ([]domain.CurriculumCourse, error) {
	if len(leaves) == 0 {
		return nil, nil
	}
	sem := make(chan struct{}, 4)
	results := make([][]domain.CurriculumCourse, len(leaves))
	var wg sync.WaitGroup
	for i, leaf := range leaves {
		wg.Add(1)
		go func(idx int, ln rawTreeNode) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()

			ep := "xsxyqk_cxJxzxjhxfyqFKcxx"
			if ln.planCourses {
				ep = "xsxyqk_cxJxzxjhxfyqKcxx"
			}
			target := a.base + "/xsxy/" + ep + ".html"
			form := plainForm([]kvPair{
				{"fromXh_id", ""},
				{"xfyqjd_id", ln.node.ID},
				{"xh_id", xhID},
			})
			body, err := a.postFormJSON(ctx, a.session.SlowClient(), target, form, referer)
			if err != nil {
				return
			}
			results[idx] = parseLeafCoursesJSON(body, ln.node.ID)
		}(i, leaf)
	}
	wg.Wait()

	var all []domain.CurriculumCourse
	for _, r := range results {
		all = append(all, r...)
	}
	return all, nil
}

func parseLeafCoursesJSON(body, nodeID string) []domain.CurriculumCourse {
	root, err := parseJSONAny(body)
	if err != nil {
		return nil
	}
	arr := extractArray(root)
	out := make([]domain.CurriculumCourse, 0, len(arr))
	for idx, el := range arr {
		item := asObj(el)
		if item == nil {
			continue
		}
		name := CleanText(jText(item, "KCMC", "kcmc"))
		code := jText(item, "KCH", "kch")
		if name == "" && code == "" {
			continue
		}
		if name == "" {
			name = code
		}
		idPart := jText(item, "KCH_ID", "kch_id")
		if idPart == "" {
			idPart = code
		}
		if idPart == "" {
			idPart = name
		}
		termText := joinDistinctNonEmpty(jText(item, "XNMC", "xnmc"), jText(item, "XQMMC", "xqmmc"))
		if termText != "" {
			termText = strings.ReplaceAll(termText+" 学期", "学期 学期", "学期")
		}
		bestScore := CleanText(jText(item, "MAXCJ", "CJ", "maxcj", "cj"))
		if bestScore == "未开放" {
			bestScore = ""
		}
		out = append(out, domain.CurriculumCourse{
			ID:            fmt.Sprintf("%s|%s|%d", nodeID, idPart, idx),
			NodeID:        nodeID,
			SortIndex:     idx,
			Status:        statusMap[jText(item, "XDZT", "xdzt")],
			TermText:      termText,
			Code:          code,
			Name:          name,
			Credit:        jText(item, "XF", "xf"),
			BestScore:     bestScore,
			GPA:           jText(item, "JD", "jd"),
			SuggestedTerm: joinDistinctNonEmpty(jText(item, "JYXDXNMC", "JYXDXNM"), jText(item, "JYXDXQMC")),
		})
	}
	return out
}

func normalizeTree(raw []domain.CurriculumNode) []domain.CurriculumNode {
	seen := make(map[string]struct{})
	unique := make([]domain.CurriculumNode, 0, len(raw))
	for _, n := range raw {
		if _, dup := seen[n.ID]; dup {
			continue
		}
		seen[n.ID] = struct{}{}
		unique = append(unique, n)
	}
	parentOf := make(map[string]string, len(unique))
	for i := range unique {
		if unique[i].ParentID != "" {
			if _, ok := seen[unique[i].ParentID]; !ok {
				unique[i].ParentID = ""
			}
		}
		parentOf[unique[i].ID] = unique[i].ParentID
	}
	for i := range unique {
		depth := 0
		cur := unique[i].ParentID
		for cur != "" && depth < 8 {
			depth++
			cur = parentOf[cur]
		}
		unique[i].Depth = depth
	}
	return unique
}

// ---------------------------------------------------------------- Messages

func (a *API) FetchMessages(ctx context.Context) (*MessageBatch, error) {
	page := a.base + "/xtgl/index_cxDbsy.html?flag=1"
	htmlBody, _ := a.getRaw(ctx, a.session.BusinessClient(), page)

	flags := make([]string, 0)
	for _, m := range msgFlagRe.FindAllStringSubmatch(htmlBody, -1) {
		flags = append(flags, m[1])
	}
	flags = dedupStrings(flags)
	unreadFlag := "1"
	if len(flags) > 0 {
		unreadFlag = flags[0]
	}
	readFlag := "2"
	for _, f := range flags {
		if f != unreadFlag {
			readFlag = f
			break
		}
	}

	endpoints := dedupStrings(append(
		filterStrings(a.discoverActions(htmlBody), func(s string) bool {
			return strings.Contains(strings.ToLower(s), "dotype=query")
		}),
		a.base+"/xtgl/index_cxDbsy.html?doType=query",
	))

	fetchFlag := func(flag string, read bool) ([]domain.JwxtMessage, error) {
		var lastErr error
		for _, ep := range endpoints {
			target := ep
			if !strings.Contains(target, "flag=") {
				target += "&flag=" + flag
			}
			body, err := a.postFormJSON(ctx, a.session.BusinessClient(), target, jqGridForm([]kvPair{{"flag", flag}}, 50), page)
			if err != nil {
				lastErr = err
				continue
			}
			msgs, err := parseMessagesJSON(body, read)
			if err != nil {
				lastErr = err
				continue
			}
			return msgs, nil
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, errors.New("消息查询失败")
	}

	unread, err := fetchFlag(unreadFlag, false)
	if err != nil {
		return nil, err
	}
	read, rerr := fetchFlag(readFlag, true)
	return &MessageBatch{
		Unread: unread,
		Read:   read,
		ReadOK: rerr == nil,
	}, nil
}

func parseMessagesJSON(body string, read bool) ([]domain.JwxtMessage, error) {
	root, err := parseJSONAny(body)
	if err != nil {
		return nil, errors.New("教务响应不是有效 JSON")
	}
	arr := extractArray(root)
	seen := make(map[string]struct{})
	var out []domain.JwxtMessage
	for _, el := range arr {
		item := asObj(el)
		if item == nil {
			continue
		}
		full := CleanText(jText(item, "xxnr", "xxbt", "nr", "content"))
		raw := CleanText(jText(item, "xxbt", "xxbtjc", "bt", "title"))
		if full == "" && raw == "" {
			continue
		}
		src := full
		if src == "" {
			src = raw
		}
		title := ""
		content := src
		if m := msgPrefixRe.FindStringSubmatch(src); len(m) >= 2 {
			title = m[1]
			content = strings.TrimLeft(strings.TrimPrefix(src, title), ":： ")
		} else {
			title = CleanText(jText(item, "xxbtjc"))
			if title == "" {
				title = "教务消息"
			}
		}
		createdAt := jText(item, "cjsj", "fbsj", "tjsj", "fssj", "xxsj", "sj")
		id := sha256Hex(title + content + createdAt)
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, domain.JwxtMessage{
			ID:        id,
			Title:     title,
			Content:   content,
			Role:      CleanText(jText(item, "jsmc", "dxlxmc", "jsdm")),
			CreatedAt: createdAt,
			Read:      read,
		})
	}
	return out, nil
}

// ---------------------------------------------------------------- Filtered Courses

func (a *API) FetchFilteredCourses(ctx context.Context) ([]domain.FilteredCourse, error) {
	page := a.base + "/xsxk/tjxkyzb_cxSxResultTjxkYzb.html?gnmkdm=N253513&layout=default"
	ep := a.base + "/xsxk/tjxkyzb_cxSxResultTjxkYzb.html?doType=query&gnmkdm=N253513"
	a.warmUp(ctx, page)
	form := plainForm([]kvPair{
		{"currentPage", "1"},
		{"currentResult", "0"},
		{"entityOrField", "false"},
		{"limit", "15"},
		{"offset", "0"},
		{"pageNo", "0"},
		{"pageSize", "15"},
		{"showCount", "1500"},
		{"sortName", " "},
		{"sortOrder", "asc"},
	})
	body, err := a.postFormJSON(ctx, a.session.BusinessClient(), ep, form, page)
	if err != nil {
		return nil, err
	}
	return parseFilteredJSON(body)
}

func parseFilteredJSON(body string) ([]domain.FilteredCourse, error) {
	root, err := parseJSONAny(body)
	if err != nil {
		return nil, errors.New("教务响应不是有效 JSON")
	}
	arr := extractArray(root)
	seen := make(map[string]struct{})
	var out []domain.FilteredCourse
	cleanLines := func(raw string) string {
		return CleanText(brRe.ReplaceAllString(raw, ", "))
	}
	for _, el := range arr {
		item := asObj(el)
		if item == nil {
			continue
		}
		name := CleanText(jText(item, "kcmc"))
		if name == "" {
			continue
		}
		code := jText(item, "kch", "kch_id")
		className := CleanText(jText(item, "jxbmc"))
		selectedAt := jText(item, "xksj")
		id := fmt.Sprintf("%s|%s|%s|%s", code, className, selectedAt, name)
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		teacher := ""
		if parts := strings.Split(jText(item, "jsxx"), "/"); len(parts) > 1 {
			teacher = CleanText(parts[1])
		}
		out = append(out, domain.FilteredCourse{
			ID:         id,
			Name:       name,
			Code:       code,
			Teacher:    teacher,
			ClassName:  className,
			Time:       cleanLines(jText(item, "sksj")),
			Place:      cleanLines(jText(item, "jxdd")),
			Mode:       CleanText(jText(item, "jxms")),
			SelectedAt: selectedAt,
		})
	}
	return out, nil
}

// ---------------------------------------------------------------- Probe Evaluation (read-only)

func (a *API) ProbeEvaluation(ctx context.Context) (*EvaluationStatus, error) {
	ep := a.base + "/xspjgl/xspj_cxXspjIndex.html?doType=details&gnmkdm=N401605&layout=default"
	body, err := a.getRaw(ctx, a.session.BusinessClient(), ep)
	if err != nil {
		return nil, err
	}
	if looksLikeLogin(body) {
		return nil, &session.SessionExpiredError{Message: "教务会话已失效，请重新登录", RequiresUserAction: true}
	}
	text := body
	if strings.HasPrefix(strings.TrimSpace(body), "<") {
		text = parseHTML(body).text()
	}
	if strings.Contains(text, "未到评价时间") || strings.Contains(text, "不在评价时间") || strings.Contains(text, "评价已结束") {
		return &EvaluationStatus{Open: false}, nil
	}
	return &EvaluationStatus{
		Open:      true,
		Pending:   extractCount(text, `未评\D{0,6}(\d+)`),
		Saved:     extractCount(text, `已?保存\D{0,6}(\d+)`),
		Submitted: extractCount(text, `已?提交\D{0,6}(\d+)`),
	}, nil
}

// ---------------------------------------------------------------- Textbooks (read-only)

func (a *API) FetchTextbooks(ctx context.Context, term domain.Term) ([]domain.Textbook, error) {
	page := a.base + "/jcydgl/xsjcyd_cxXsjcydIndex.html?gnmkdm=N253545&layout=default"
	htmlBody, err := a.getRaw(ctx, a.session.BusinessClient(), page)
	if err != nil {
		return nil, err
	}
	if looksLikeLogin(htmlBody) {
		return nil, &session.SessionExpiredError{Message: "教务会话已失效，请重新登录", RequiresUserAction: true}
	}

	doc := parseHTML(htmlBody)
	pageText := doc.text()

	var sb strings.Builder
	sb.WriteString(htmlBody)
	scripts := doc.findAll(func(n *htmlNode) bool { return n.Tag == "script" && n.attr("src") != "" })
	fetched := 0
	for _, sc := range scripts {
		if fetched >= 3 {
			break
		}
		src := sc.attr("src")
		lsrc := strings.ToLower(src)
		if !strings.Contains(lsrc, "jcyd") && !strings.Contains(lsrc, "xsjc") {
			continue
		}
		absURL := resolveJwxtURL(page, src)
		if js, err := a.getRaw(ctx, a.session.BusinessClient(), absURL); err == nil {
			sb.WriteByte('\n')
			sb.WriteString(js)
			fetched++
		}
	}

	discovered := make([]string, 0)
	for _, act := range a.discoverActions(sb.String()) {
		lact := strings.ToLower(act)
		if (!strings.Contains(lact, "xsjcyd_cx") && !strings.Contains(lact, "jcydgl/")) || strings.Contains(lact, "layout=default") {
			continue
		}
		u := act
		if !strings.Contains(strings.ToLower(u), "dotype=") {
			if strings.Contains(u, "?") {
				u += "&doType=query"
			} else {
				u += "?doType=query"
			}
		}
		if !strings.Contains(strings.ToLower(u), "gnmkdm=") {
			u += "&gnmkdm=N253545"
		}
		discovered = append(discovered, u)
	}
	discovered = append(discovered,
		a.base+"/jcydgl/xsjcyd_cxXsjcydIndex.html?doType=query&gnmkdm=N253545",
		a.base+"/jcydgl/xsjcyd_cxXsjcyd.html?doType=query&gnmkdm=N253545",
		a.base+"/jcydgl/xsjcyd_cxXsjcydxx.html?doType=query&gnmkdm=N253545",
		a.base+"/jcydgl/xsjcyd_cxXsjcydList.html?doType=query&gnmkdm=N253545",
	)
	endpoints := dedupStrings(discovered)

	var lastErr error
	for _, ep := range endpoints {
		form := jqGridForm([]kvPair{
			{"xnm", term.XNM},
			{"xqm", term.XQM},
			{"jc", ""},
			{"kcmc", ""},
		}, 100)
		body, err := a.postFormJSON(ctx, a.session.BusinessClient(), ep, form, page)
		if err != nil {
			lastErr = err
			continue
		}
		items, err := parseTextbooksJSON(body, term)
		if err != nil {
			lastErr = err
			continue
		}
		return items, nil
	}

	if fromTable := parseTextbooksFromHTML(doc, term); len(fromTable) > 0 {
		return fromTable, nil
	}
	if strings.Contains(pageText, "未开放") || strings.Contains(pageText, "不在教材") || strings.Contains(pageText, "暂未开放") {
		return nil, errors.New("教材信息暂未开放")
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("教材信息查询失败")
}

func parseTextbooksJSON(body string, fallback domain.Term) ([]domain.Textbook, error) {
	root, err := parseJSONAny(body)
	if err != nil {
		return nil, errors.New("教务响应不是有效 JSON")
	}
	arr := extractArray(root)
	seen := make(map[string]struct{})
	var out []domain.Textbook
	for _, el := range arr {
		item := asObj(el)
		if item == nil {
			continue
		}
		bookName := CleanText(jText(item, "jcmc", "JCMC", "sm", "SM", "jc", "JC", "jc_mc", "bookName"))
		courseName := CleanText(jText(item, "kcmc", "KCMC", "kc", "KC", "kc_mc"))
		if bookName == "" && courseName == "" {
			continue
		}
		year := jText(item, "xnm", "XNM")
		if len(year) != 4 || !year4Re.MatchString(year) {
			year = fallback.XNM
		}
		sem := jText(item, "xqm", "XQM")
		if sem != "3" && sem != "12" && sem != "16" {
			sem = fallback.XQM
		}
		courseCode := jText(item, "kch", "KCH", "kcdm", "KCDM", "kch_id")
		author := CleanText(jText(item, "zz", "ZZ", "zb", "ZB", "jczz", "JCZZ", "bzz", "BZZ", "zbr", "ZBR", "dyzz", "DYZZ"))
		edition := CleanText(jText(item, "bb", "BB", "bc", "BC", "jcbb", "JCBB", "bcmc", "BCMC", "bbh", "BBH", "cbbbh", "CBBBH"))
		isbn := CleanText(jText(item, "isbn", "ISBN", "sh", "SH", "jcsh", "JCSH", "jcbh", "JCBH", "cbh", "CBH"))
		displayBook := bookName
		if displayBook == "" {
			displayBook = "未指定教材"
		}
		cKey := courseCode
		if cKey == "" {
			cKey = courseName
		}
		eKey := isbn
		if eKey == "" {
			eKey = edition
		}
		id := fmt.Sprintf("%s|%s|%s|%s|%s|%s", year, sem, cKey, displayBook, eKey, author)
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, domain.Textbook{
			ID:          id,
			XNM:         year,
			XQM:         sem,
			CourseName:  courseName,
			CourseCode:  courseCode,
			ClassName:   CleanText(jText(item, "jxbmc", "JXBMC", "jxb", "JXB")),
			Teacher:     CleanText(jText(item, "jsxm", "JSXM", "jzgmc", "JZGMC", "rkjs", "RKJS")),
			BookName:    displayBook,
			Author:      author,
			Publisher:   CleanText(jText(item, "cbs", "CBS", "cbsmc", "CBSMC", "jccbs", "JCCBS", "cbdw", "CBDW")),
			Edition:     edition,
			ISBN:        isbn,
			PublishDate: CleanText(jText(item, "cbsj", "CBSJ", "cbny", "CBNY", "cbrq", "CBRQ", "cbnf", "CBNF")),
			Price:       CleanText(jText(item, "dj", "DJ", "jcdj", "JCDJ", "jg", "JG", "lsj", "LSJ")),
			Category:    CleanText(jText(item, "jclb", "JCLB", "jclbmc", "JCLBMC", "jclx", "JCLX", "jclxmc", "JCLXMC", "jcxz", "JCXZ", "jcxzmc", "JCXZMC")),
		})
	}
	return out, nil
}

func parseTextbooksFromHTML(doc *htmlNode, term domain.Term) []domain.Textbook {
	seen := make(map[string]struct{})
	var out []domain.Textbook
	for _, table := range doc.findAll(func(n *htmlNode) bool { return n.Tag == "table" }) {
		ths := table.findAll(func(n *htmlNode) bool { return n.Tag == "th" })
		if len(ths) == 0 {
			continue
		}
		headers := make([]string, len(ths))
		for i, th := range ths {
			headers[i] = th.text()
		}
		idxOf := func(match func(string) bool) int {
			for i, h := range headers {
				if match(h) {
					return i
				}
			}
			return -1
		}
		bookIdx := idxOf(func(h string) bool { return strings.Contains(h, "教材") || strings.Contains(h, "书名") })
		if bookIdx < 0 {
			continue
		}
		courseIdx := idxOf(func(h string) bool {
			return strings.Contains(h, "课程") && !strings.Contains(h, "号") && !strings.Contains(h, "代码")
		})
		codeIdx := idxOf(func(h string) bool { return strings.Contains(h, "课程号") || strings.Contains(h, "课程代码") })
		teacherIdx := idxOf(func(h string) bool { return strings.Contains(h, "教师") })
		authorIdx := idxOf(func(h string) bool { return strings.Contains(h, "作者") || strings.Contains(h, "主编") || strings.Contains(h, "编者") })
		pubIdx := idxOf(func(h string) bool { return strings.Contains(h, "出版社") })
		edIdx := idxOf(func(h string) bool { return strings.Contains(h, "版次") || strings.Contains(h, "版本") })
		isbnIdx := idxOf(func(h string) bool { return strings.Contains(strings.ToUpper(h), "ISBN") || strings.Contains(h, "书号") })
		dateIdx := idxOf(func(h string) bool {
			return strings.Contains(h, "出版") && (strings.Contains(h, "时间") || strings.Contains(h, "日期") || strings.Contains(h, "年月"))
		})
		priceIdx := idxOf(func(h string) bool { return strings.Contains(h, "定价") || strings.Contains(h, "单价") || strings.Contains(h, "价格") })
		catIdx := idxOf(func(h string) bool { return strings.Contains(h, "类别") || strings.Contains(h, "类型") || strings.Contains(h, "性质") })

		tbody := table.findFirst(func(n *htmlNode) bool { return n.Tag == "tbody" })
		if tbody == nil {
			tbody = table
		}
		for rIdx, tr := range tbody.findAll(func(n *htmlNode) bool { return n.Tag == "tr" }) {
			tds := tr.findAll(func(n *htmlNode) bool { return n.Tag == "td" })
			if len(tds) == 0 {
				continue
			}
			cell := func(i int) string {
				if i >= 0 && i < len(tds) {
					return CleanText(tds[i].text())
				}
				return ""
			}
			bookName := cell(bookIdx)
			courseName := cell(courseIdx)
			if bookName == "" && courseName == "" {
				continue
			}
			edition := cell(edIdx)
			isbn := cell(isbnIdx)
			author := cell(authorIdx)
			bKey := bookName
			if bKey == "" {
				bKey = fmt.Sprintf("row%d", rIdx)
				bookName = "未指定教材"
			}
			cKey := cell(codeIdx)
			if cKey == "" {
				cKey = courseName
			}
			eKey := isbn
			if eKey == "" {
				eKey = edition
			}
			id := fmt.Sprintf("%s|%s|%s|%s|%s|%s", term.XNM, term.XQM, cKey, bKey, eKey, author)
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, domain.Textbook{
				ID:          id,
				XNM:         term.XNM,
				XQM:         term.XQM,
				CourseName:  courseName,
				CourseCode:  cell(codeIdx),
				Teacher:     cell(teacherIdx),
				BookName:    bookName,
				Author:      author,
				Publisher:   cell(pubIdx),
				Edition:     edition,
				ISBN:        isbn,
				PublishDate: cell(dateIdx),
				Price:       cell(priceIdx),
				Category:    cell(catIdx),
			})
		}
	}
	return out
}

// ---------------------------------------------------------------- Internal Helpers

type kvPair struct{ k, v string }

func jqGridForm(extra []kvPair, showCount int) url.Values {
	f := plainForm(extra)
	f.Set("_search", "false")
	f.Set("nd", strconv.FormatInt(time.Now().UnixMilli(), 10))
	f.Set("queryModel.showCount", strconv.Itoa(showCount))
	f.Set("queryModel.currentPage", "1")
	f.Set("queryModel.sortName", "")
	f.Set("queryModel.sortOrder", "asc")
	f.Set("time", "0")
	return f
}

func plainForm(pairs []kvPair) url.Values {
	f := url.Values{}
	for _, p := range pairs {
		f.Add(p.k, p.v)
	}
	return f
}

func (a *API) discoverActions(htmlBody string) []string {
	if htmlBody == "" {
		return nil
	}
	normalized := strings.ReplaceAll(htmlBody, "&amp;", "&")
	var out []string
	for _, m := range actionDiscoverRe.FindAllStringSubmatch(normalized, -1) {
		p := strings.TrimPrefix(strings.TrimPrefix(m[1], "../"), "/")
		out = append(out, a.base+"/"+p)
	}
	return dedupStrings(out)
}

func (a *API) getRaw(ctx context.Context, client *http.Client, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json;q=0.9,*/*;q=0.8")
	resp, err := client.Do(req)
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
	return string(b), nil
}

func (a *API) postFormJSON(ctx context.Context, client *http.Client, rawURL string, form url.Values, referer string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Accept", "application/json, text/javascript, */*; q=0.01")
	req.Header.Set("Referer", referer)
	resp, err := client.Do(req)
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
	if strings.HasPrefix(strings.TrimSpace(body), "<") {
		if looksLikeLogin(body) {
			return "", &session.SessionExpiredError{Message: "教务会话已失效，请重新登录", RequiresUserAction: true}
		}
		return "", errors.New("教务接口返回了网页而不是数据")
	}
	return body, nil
}

func resolveJwxtURL(baseURL, href string) string {
	b, err := url.Parse(baseURL)
	if err != nil {
		return href
	}
	ref, err := url.Parse(href)
	if err != nil {
		return href
	}
	return b.ResolveReference(ref).String()
}

func extractCount(text, pattern string) int {
	re := regexp.MustCompile(pattern)
	m := re.FindStringSubmatch(text)
	if len(m) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func extractCountPassed(text string) int {
	// Match "通过 N" / "已通过 N" not preceded by 未 or 外.
	re := regexp.MustCompile(`(?:^|[^未外])已?通过\D{0,4}(\d+)`)
	m := re.FindStringSubmatch(text)
	if len(m) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func extractCountUnpassed(text string) int {
	re := regexp.MustCompile(`(?:^|[^外])未通过\D{0,4}(\d+)`)
	m := re.FindStringSubmatch(text)
	if len(m) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func dedupStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func filterStrings(in []string, pred func(string) bool) []string {
	var out []string
	for _, s := range in {
		if pred(s) {
			out = append(out, s)
		}
	}
	return out
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
