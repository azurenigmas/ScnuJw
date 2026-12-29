package moodle

import (
	"testing"
)

func TestAssignmentFileURLAndWithToken(t *testing.T) {
	a := NewAPI(nil)
	raw := "https://moodle.scnu.edu.cn/pluginfile.php/123/mod_assign/intro/lab1.pdf?forcedownload=1&token=old"
	norm := a.AssignmentFileURL(raw)
	want := "https://moodle.scnu.edu.cn/webservice/pluginfile.php/123/mod_assign/intro/lab1.pdf?forcedownload=1"
	if norm != want {
		t.Fatalf("AssignmentFileURL = %q, want %q", norm, want)
	}
	if a.AssignmentFileURL("http://moodle.scnu.edu.cn/pluginfile.php/1/a.pdf") != "" {
		t.Fatal("expected non-HTTPS URL rejected")
	}
	if a.AssignmentFileURL("https://evil.example/pluginfile.php/1/a.pdf") != "" {
		t.Fatal("expected foreign host rejected")
	}
}

func TestSecondsToMillisAndPlainText(t *testing.T) {
	if got := secondsToMillis(1700000000); got != 1700000000000 {
		t.Fatalf("secondsToMillis(sec) = %d", got)
	}
	if got := secondsToMillis(1700000000000); got != 1700000000000 {
		t.Fatalf("secondsToMillis(ms) = %d", got)
	}
	if got := plainText("<p>Hello&nbsp;<b>World</b><script>x()</script></p>"); got != "Hello World" {
		t.Fatalf("plainText = %q", got)
	}
}
