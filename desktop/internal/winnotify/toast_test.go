package winnotify

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/azurenigmas/scnujw/desktop/internal/notify"
)

func TestConstants(t *testing.T) {
	if AUMID != "com.azur.scnujw.desktop" {
		t.Errorf("AUMID = %q, want com.azur.scnujw.desktop", AUMID)
	}
	if DisplayName != "ScnuJw" {
		t.Errorf("DisplayName = %q, want ScnuJw", DisplayName)
	}
}

func TestBuildToastXMLEscapingAndWellFormed(t *testing.T) {
	msg := notify.Message{
		ID:          "assign:1",
		Kind:        notify.KindDeadline,
		Priority:    notify.PriorityNormal,
		Title:       `作业 <A & B> "引号"`,
		Body:        `内容含 '单引号' & <script>alert(1)</script>`,
		DeepLink:    `scnujw://assign/1?a=1&b=2`,
		ActionLabel: `打开 <详情>`,
	}

	raw := BuildToastXML(msg)

	// Must be valid XML
	var doc any
	if err := xml.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatalf("BuildToastXML produced invalid XML: %v\nXML: %s", err, raw)
	}

	if strings.Contains(raw, "<script>") {
		t.Errorf("XML injection not escaped: %s", raw)
	}
	if !strings.Contains(raw, "&lt;script&gt;") {
		t.Errorf("expected escaped script tag in XML: %s", raw)
	}
	if !strings.Contains(raw, `launch="scnujw://assign/1?a=1&amp;b=2"`) {
		t.Errorf("expected escaped launch attribute: %s", raw)
	}
	if !strings.Contains(raw, `content="打开 &lt;详情&gt;"`) {
		t.Errorf("expected escaped action content: %s", raw)
	}
	if strings.Contains(raw, `scenario="reminder"`) {
		t.Errorf("normal priority should not set scenario=reminder: %s", raw)
	}
	if strings.Contains(raw, `<audio silent="true"/>`) {
		t.Errorf("normal priority should not set silent audio: %s", raw)
	}
}

func TestBuildToastXMLSilentAndReminder(t *testing.T) {
	silentXML := BuildToastXML(notify.Message{
		Title:    "通信原理",
		Body:     "10:20 · 教A101",
		Priority: notify.PrioritySilent,
		DeepLink: "scnujw://timetable",
	})
	if !strings.Contains(silentXML, `<audio silent="true"/>`) {
		t.Errorf("silent message missing silent audio: %s", silentXML)
	}
	if !strings.Contains(silentXML, `content="打开"`) {
		t.Errorf("expected default action label 打开: %s", silentXML)
	}

	reminderXML := BuildToastXML(notify.Message{
		Title:    "实验报告截止",
		Body:     "剩余 1 小时",
		Priority: notify.PriorityReminder,
		DeepLink: "scnujw://assign/42",
	})
	if !strings.Contains(reminderXML, `scenario="reminder"`) {
		t.Errorf("reminder message missing scenario=reminder: %s", reminderXML)
	}
	if strings.Contains(reminderXML, `<audio silent="true"/>`) {
		t.Errorf("reminder message should not be silent: %s", reminderXML)
	}
}

func TestBuildToastXMLEmptyBodyAndNoLink(t *testing.T) {
	raw := BuildToastXML(notify.Message{
		Title:    "仅标题",
		Priority: notify.PriorityNormal,
	})
	if strings.Count(raw, "<text>") != 1 {
		t.Errorf("expected 1 <text> node for empty body, got: %s", raw)
	}
	if strings.Contains(raw, "<actions>") {
		t.Errorf("expected no <actions> when DeepLink is empty: %s", raw)
	}
	if strings.Contains(raw, "launch=") {
		t.Errorf("expected no launch attribute when DeepLink is empty: %s", raw)
	}
}

func TestToastTagAndGroupLengthLimit(t *testing.T) {
	longA := "class:" + strings.Repeat("a", 80) + ":2026-12-28:1"
	longB := "class:" + strings.Repeat("a", 80) + ":2026-12-28:2"

	tagA1 := toastTag(longA)
	tagA2 := toastTag(longA)
	tagB := toastTag(longB)

	if len(tagA1) > maxToastTagLen || len(tagB) > maxToastTagLen {
		t.Fatalf("tag exceeds %d chars: %d / %d", maxToastTagLen, len(tagA1), len(tagB))
	}
	if tagA1 != tagA2 {
		t.Errorf("toastTag not deterministic: %q != %q", tagA1, tagA2)
	}
	if tagA1 == tagB {
		t.Errorf("distinct long IDs collided: %q", tagA1)
	}
	if g := toastGroup("", notify.KindGrade); g != "grade" {
		t.Errorf("toastGroup fallback = %q, want grade", g)
	}
	if g := toastGroup("", ""); g != "default" {
		t.Errorf("toastGroup empty fallback = %q, want default", g)
	}
}
