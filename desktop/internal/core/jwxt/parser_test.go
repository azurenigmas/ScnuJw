package jwxt

import (
	"testing"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

func TestParseTimetableGradesAndExams(t *testing.T) {
	kbJSON := `{
		"xsxx": {"XH": "20240001"},
		"kbList": [{
			"kcmc": "计算机网络",
			"kch": "CS201",
			"xqj": "2",
			"jcs": "3-4",
			"zcd": "1-16周(双)",
			"cdmc": "西1-202",
			"xqmc": "汕尾校区",
			"xm": "张老师",
			"xf": "3.0"
		}]
	}`
	courses, err := parseTimetableJSON(kbJSON, "2026", "3")
	if err != nil || len(courses) != 1 {
		t.Fatalf("parseTimetableJSON: err=%v len=%d", err, len(courses))
	}
	if courses[0].DayOfWeek != 2 || courses[0].StartSection != 3 || courses[0].EndSection != 4 {
		t.Fatalf("unexpected schedule: %+v", courses[0])
	}
	if !IncludesWeek(courses[0].WeekMask, 2) || IncludesWeek(courses[0].WeekMask, 1) {
		t.Fatalf("unexpected week mask: %b", courses[0].WeekMask)
	}

	term := domain.Term{XNM: "2026", XQM: "3"}
	gradeJSON := `{
		"items": [
			{"kcmc": "软件工程", "kch": "SE1", "cj": "90", "xf": "3", "jd": "4.0", "xnm": "2026", "xqm": "3", "jxb_id": "j1", "xh_id": "x1"},
			{"kcmc": "体育", "kch": "PE1", "cj": "通过", "xf": "1", "jd": "", "xnm": "2026", "xqm": "3"},
			{"kcmc": "旧课程", "kch": "OLD", "cj": "80", "xf": "2", "jd": "3.0", "xnm": "2025", "xqm": "12"}
		]
	}`
	grades, err := parseGradesJSON(gradeJSON, term)
	if err != nil || len(grades) != 2 {
		t.Fatalf("parseGradesJSON: err=%v got=%+v", err, grades)
	}
	if grades[1].GPA != -1 {
		t.Fatalf("expected pass-only course GPA = -1, got %v", grades[1].GPA)
	}

	// Deferred / makeup duplicate merging + pending deferred GPA normalization
	deferredJSON := `{
		"items": [
			{"kcmc": "数字信号处理", "kch": "DSP01", "ksxz": "正常考试", "cj": "缓考", "xf": "3.0", "jd": "0", "xnm": "2026", "xqm": "3", "jxb_id": "j-dsp", "xh_id": "x1", "kcxzmc": "必修", "khfsmc": "考试"},
			{"kcmc": "数字信号处理", "kch": "DSP01", "ksxz": "缓考", "cj": "88", "xf": "3.0", "jd": "3.80", "xnm": "2026", "xqm": "3"},
			{"kcmc": "通信原理", "kch": "CP01", "ksxz": "正常考试", "cj": "缓考", "xf": "3.0", "jd": "0", "xnm": "2026", "xqm": "3"},
			{"kcmc": "高等数学", "kch": "M1", "ksxz": "正常考试", "cj": "45", "xf": "4.0", "jd": "0", "xnm": "2026", "xqm": "3"},
			{"kcmc": "高等数学", "kch": "M1", "ksxz": "补考一", "cj": "60", "xf": "4.0", "jd": "1.0", "xnm": "2026", "xqm": "3"},
			{"kcmc": "体育", "kch": "PE2", "ksxz": "正常考试", "cj": "不通过", "xf": "1.0", "jd": "0", "xnm": "2026", "xqm": "3"},
			{"kcmc": "体育", "kch": "PE2", "ksxz": "补考一", "cj": "通过", "xf": "1.0", "jd": "", "xnm": "2026", "xqm": "3"}
		]
	}`
	mergedGrades, err := parseGradesJSON(deferredJSON, term)
	if err != nil || len(mergedGrades) != 4 {
		t.Fatalf("parseGradesJSON deferred: err=%v got=%+v", err, mergedGrades)
	}
	if mergedGrades[0].Score != "88" || mergedGrades[0].GPA != 3.80 || mergedGrades[0].JxbID != "j-dsp" || mergedGrades[0].CourseType != "必修" {
		t.Fatalf("expected deferred final grade merged with metadata, got %+v", mergedGrades[0])
	}
	if mergedGrades[1].Score != "缓考" || mergedGrades[1].GPA != -1 {
		t.Fatalf("expected pending deferred course GPA = -1, got %+v", mergedGrades[1])
	}
	if mergedGrades[2].Score != "60" || mergedGrades[2].GPA != 1.0 {
		t.Fatalf("expected makeup pass to beat initial fail, got %+v", mergedGrades[2])
	}
	if mergedGrades[3].Score != "通过" || mergedGrades[3].GPA != -1 {
		t.Fatalf("expected pass to beat fail even with empty jd, got %+v", mergedGrades[3])
	}
	wgpa, ok := WeightedGPA(mergedGrades)
	want := (3.80*3.0 + 1.0*4.0) / 7.0
	if !ok || wgpa < want-1e-6 || wgpa > want+1e-6 {
		t.Fatalf("WeightedGPA = (%v, %v), want (%v, true)", wgpa, ok, want)
	}
	if _, ok := WeightedGPA([]domain.Grade{{Score: "缓考", GPA: 0, Credit: 3}}); ok {
		t.Fatalf("expected cached pending deferred grade excluded from WeightedGPA")
	}

	detailHTML := `<table><tr><td>【平时】</td><td>30 %</td><td>95</td></tr><tr><td>【期末】</td><td>70%</td><td>88</td></tr></table>`
	details := parseGradeDetailHTML(detailHTML)
	if len(details) != 2 || details[0].Name != "平时" || details[0].Ratio != "30%" || details[1].Score != "88" {
		t.Fatalf("parseGradeDetailHTML: %+v", details)
	}

	examJSON := `{"items": [{"kcmc": "软件工程", "kssj": "2027-01-12(09:00-11:00)", "cdmc": "北201", "cdxqmc": "汕尾校区", "zwh": "未放开不可查", "ksmc": "期末考试", "xnm": "2026", "xqm": "3"}]}`
	exams, err := parseExamsJSON(examJSON, term)
	if err != nil || len(exams) != 1 {
		t.Fatalf("parseExamsJSON: err=%v got=%+v", err, exams)
	}
	if exams[0].Seat != "" || exams[0].Timestamp == 0 {
		t.Fatalf("unexpected exam: %+v", exams[0])
	}
}

func TestParseMessagesAndAcademicTree(t *testing.T) {
	msgJSON := `{"items": [{"xxbt": "调课提醒:王老师于第12周顺延", "xxnr": "调课提醒:王老师于第12周顺延", "cjsj": "2026-11-26"}]}`
	msgs, err := parseMessagesJSON(msgJSON, false)
	if err != nil || len(msgs) != 1 || msgs[0].Title != "调课提醒" || msgs[0].Content != "王老师于第12周顺延" {
		t.Fatalf("parseMessagesJSON: err=%v got=%+v", err, msgs)
	}

	treeHTML := `
		<li id='liA' class='x' fxfyqjd_id='' xfyqzjdgx='1'>
		<p class='title1' id='pA' yxxf='12' yqzdxf='20' sftg='0'>" + "通识必修&nbsp;
		<li id='liB' class='x' fxfyqjd_id='A' xfyqzjdgx='0'>
		<p class='title1' id='pB' yxxf='12' yqzdxf='12' sftg='1'>" + "思政模块&nbsp;
		xfyqjd_id='B' jdkcsx='1' leaf='' sfmjd='1'
	`
	raw := parseTreeNodes(treeHTML)
	if len(raw) != 2 {
		t.Fatalf("parseTreeNodes len = %d", len(raw))
	}
	if !raw[1].leaf || !raw[1].planCourses || !raw[1].node.Satisfied {
		t.Fatalf("unexpected leaf node: %+v", raw[1])
	}
	nodes := normalizeTree([]domain.CurriculumNode{raw[0].node, raw[1].node})
	if nodes[0].Depth != 0 || nodes[1].Depth != 1 {
		t.Fatalf("unexpected depths: %+v", nodes)
	}
}

func TestParseEvalFormAndJudge(t *testing.T) {
	formHTML := `
	<div class="panel-pjdx" data-xspfb_id="fb1" data-pjmbmc="模板A" data-pjmbmcb_id="mb1">
		<div class="row"><div class="col-sm-8">当前评价课程为：软件工程</div></div>
		<table class="table-xspj" data-pjzbxm_id="root1">
			<tr class="tr-xspj" data-pjzbxm_id="i1" data-pfdjdmb_id="d1" data-sfbt="1">
				<td>教学态度</td>
				<td>
					<label><input type="radio" data-pfdjdmxmb_id="opt1" checked /><span>非常满意</span></label>
					<label><input type="radio" data-pfdjdmxmb_id="opt2" /><span>满意</span></label>
				</td>
			</tr>
		</table>
		<textarea name="py">老师讲解清晰</textarea>
	</div>`
	form := parseEvalFormHTML(formHTML)
	if form.ParentPjzbxmID != "root1" || len(form.Indicators) != 1 {
		t.Fatalf("parseEvalFormHTML: %+v", form)
	}
	if form.Indicators[0].Selected != "opt1" || len(form.Indicators[0].Options) != 2 {
		t.Fatalf("unexpected indicator: %+v", form.Indicators[0])
	}
	if form.Comment != "老师讲解清晰" {
		t.Fatalf("Comment = %q", form.Comment)
	}

	course := domain.EvalCourse{JxbID: "j1", KchID: "k1", JghID: "g1"}
	vals := buildEvalFields(course, form, true)
	if vals == nil || vals.Get("tjzt") != "1" || vals.Get("modelList[0].xspjList[0].childXspjList[0].pfdjdmxmb_id") != "opt1" {
		t.Fatalf("unexpected eval fields: %v", vals)
	}

	if ok, _ := judgeEvalResponse(200, `{"flag":"1","msg":"提交成功"}`); !ok {
		t.Fatal("expected JSON flag=1 success")
	}
	if ok, _ := judgeEvalResponse(200, `保存失败，请完成所有评分`); ok {
		t.Fatal("expected failure text rejected")
	}
	if ok, _ := judgeEvalResponse(200, `保存成功`); !ok {
		t.Fatal("expected plain success accepted")
	}
}
