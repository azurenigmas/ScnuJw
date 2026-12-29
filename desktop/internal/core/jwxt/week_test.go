package jwxt

import (
	"reflect"
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

func TestWeekParser(t *testing.T) {
	cases := []struct {
		in   string
		want []int
	}{
		{"", nil},
		{"1-4周", []int{1, 2, 3, 4}},
		{"1-7周(单)", []int{1, 3, 5, 7}},
		{"2,4,6-10周(双)", []int{2, 4, 6, 8, 10}},
		{"1-3,5-7周(单)", []int{1, 3, 5, 7}},
		{"1-7周(单),9-12周", []int{1, 3, 5, 7, 9, 10, 11, 12}},
		{"第1-3周;第5周", []int{1, 2, 3, 5}},
		{"10-8周", []int{8, 9, 10}},
		{"1 3 5-6周", []int{1, 3, 5, 6}},
	}
	for _, tc := range cases {
		got := ParseWeekNumbers(tc.in)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ParseWeekNumbers(%q) = %v, want %v", tc.in, got, tc.want)
		}
		mask := WeekMask(tc.in)
		for _, w := range tc.want {
			if !IncludesWeek(mask, w) {
				t.Errorf("IncludesWeek(mask(%q), %d) = false", tc.in, w)
			}
		}
	}
}

func TestSemesterMath(t *testing.T) {
	if got := CurrentTerm(time.Date(2026, 9, 10, 0, 0, 0, 0, time.Local)); got != (domain.Term{XNM: "2026", XQM: "3"}) {
		t.Fatalf("Sep term = %+v", got)
	}
	if got := CurrentTerm(time.Date(2027, 1, 5, 0, 0, 0, 0, time.Local)); got != (domain.Term{XNM: "2026", XQM: "3"}) {
		t.Fatalf("Jan term = %+v", got)
	}
	if got := CurrentTerm(time.Date(2027, 3, 1, 0, 0, 0, 0, time.Local)); got != (domain.Term{XNM: "2026", XQM: "12"}) {
		t.Fatalf("Mar term = %+v", got)
	}
	if got := NextTerm(domain.Term{XNM: "2026", XQM: "3"}); got != (domain.Term{XNM: "2026", XQM: "12"}) {
		t.Fatalf("NextTerm(3) = %+v", got)
	}
	if got := NextTerm(domain.Term{XNM: "2026", XQM: "12"}); got != (domain.Term{XNM: "2027", XQM: "3"}) {
		t.Fatalf("NextTerm(12) = %+v", got)
	}
	if got := PreviousTerm(domain.Term{XNM: "2026", XQM: "3"}); got != (domain.Term{XNM: "2025", XQM: "12"}) {
		t.Fatalf("PreviousTerm(3) = %+v", got)
	}

	start := time.Date(2026, 9, 7, 0, 0, 0, 0, time.Local) // Monday
	if w := WeekOf(start, time.Date(2026, 9, 1, 0, 0, 0, 0, time.Local)); w != 1 {
		t.Fatalf("WeekOf before start = %d", w)
	}
	if w := WeekOf(start, time.Date(2026, 9, 14, 0, 0, 0, 0, time.Local)); w != 2 {
		t.Fatalf("WeekOf week 2 = %d", w)
	}
	if d := DaysUntilStart(start, time.Date(2026, 9, 5, 0, 0, 0, 0, time.Local)); d != 2 {
		t.Fatalf("DaysUntilStart = %d", d)
	}
	if got := TermShortLabel(domain.Term{XNM: "2026", XQM: "3"}); got != "2026-27 秋" {
		t.Fatalf("TermShortLabel = %q", got)
	}
}
