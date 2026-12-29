package cert

import (
	"bytes"
	"context"
	"testing"
)

func TestFileNameOf(t *testing.T) {
	if got := fileNameOf(`attachment; filename*=UTF-8''%E6%88%90%E7%BB%A9%E5%8D%95.pdf`, "fb.pdf"); got != "成绩单.pdf" {
		t.Fatalf("encoded filename = %q", got)
	}
	if got := fileNameOf(`attachment; filename="a/b:c.pdf"`, "fb.pdf"); got != "a_b_c.pdf" {
		t.Fatalf("sanitized filename = %q", got)
	}
	if got := fileNameOf("", "fallback.pdf"); got != "fallback.pdf" {
		t.Fatalf("fallback filename = %q", got)
	}
}

func TestImageBytesDataURI(t *testing.T) {
	c := NewClient(nil)
	got, err := c.imageBytes(context.Background(), "data:image/png;base64,aGVsbG8=")
	if err != nil || !bytes.Equal(got, []byte("hello")) {
		t.Fatalf("imageBytes = %q, err=%v", got, err)
	}
}
