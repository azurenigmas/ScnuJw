package sync

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/azurenigmas/scnujw/desktop/internal/core/store"
	"github.com/azurenigmas/scnujw/desktop/internal/domain"
)

func TestBackoffAndInterval(t *testing.T) {
	if BackoffDuration(1) != 30*time.Minute {
		t.Fatalf("streak 1 = %v", BackoffDuration(1))
	}
	if BackoffDuration(2) != 60*time.Minute {
		t.Fatalf("streak 2 = %v", BackoffDuration(2))
	}
	if BackoffDuration(3) != 120*time.Minute || BackoffDuration(10) != 120*time.Minute {
		t.Fatalf("streak 3+ = %v", BackoffDuration(3))
	}
	if NormalizeInterval(0) != 0 || NormalizeInterval(-5) != 0 {
		t.Fatal("expected manual = 0")
	}
	if NormalizeInterval(10) != 15 || NormalizeInterval(25) != 30 || NormalizeInterval(90) != 60 {
		t.Fatal("unexpected interval normalization")
	}
}

func TestIsStale15mTTL(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	if !IsStale(0, now) {
		t.Fatal("missing timestamp should be stale")
	}
	if IsStale(now.Add(-14*time.Minute-59*time.Second).UnixMilli(), now) {
		t.Fatal("14m59s ago should not be stale")
	}
	if !IsStale(now.Add(-15*time.Minute).UnixMilli(), now) {
		t.Fatal("exact 15m TTL should be stale")
	}
	if !IsStale(now.Add(-20*time.Minute).UnixMilli(), now) {
		t.Fatal("20m ago should be stale")
	}
}

func TestDiffNewGradesScoreAwareAndBaselineSuppression(t *testing.T) {
	grades := []domain.Grade{
		{ID: "g1", Name: "A", Score: "90"},
		{ID: "g2", Name: "B", Score: "88"},
		{ID: "g3", Name: "C", Score: "未出"},
		{ID: "g4", Name: "D", Score: "—"},
		{ID: "g5", Name: "E", Score: ""},
	}

	// First-sync baseline suppression when prev is empty/nil
	if got := diffNewGrades(nil, grades); len(got) != 0 {
		t.Fatalf("expected baseline suppression on nil prev, got %+v", got)
	}
	if got := diffNewGrades(map[string]string{}, grades); len(got) != 0 {
		t.Fatalf("expected baseline suppression on empty prev, got %+v", got)
	}

	// New grade g2 detected; blank/"未出"/"—" scores ignored
	prev := map[string]string{"g1": "90"}
	got := diffNewGrades(prev, grades)
	if len(got) != 1 || got[0].ID != "g2" {
		t.Fatalf("expected only g2 as new, got %+v", got)
	}

	// Grade transitioning from "未出" -> "95" or score revision "88" -> "91" triggers diff
	prev2 := map[string]string{"g1": "90", "g2": "88", "g3": "未出", "g4": "—"}
	updated := []domain.Grade{
		{ID: "g1", Name: "A", Score: "90"},
		{ID: "g2", Name: "B", Score: "91"},
		{ID: "g3", Name: "C", Score: "95"},
		{ID: "g4", Name: "D", Score: "未出"},
	}
	got2 := diffNewGrades(prev2, updated)
	if len(got2) != 2 || got2[0].ID != "g2" || got2[1].ID != "g3" {
		t.Fatalf("expected g2 (score changed) and g3 (unreleased->95), got %+v", got2)
	}
}

func TestEmptyTimetableGuard(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "scnujw.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	cached := []domain.Course{{
		ID: "c1", Name: "计算机网络", Code: "CS101", DayOfWeek: 1, StartSection: 1, EndSection: 2,
		XNM: "2026", XQM: "3",
	}}
	if err := replaceCoursesGuarded(ctx, st, "2026", "3", cached); err != nil {
		t.Fatalf("seed courses: %v", err)
	}

	// Transient empty list must NOT wipe existing cached courses
	if err := replaceCoursesGuarded(ctx, st, "2026", "3", nil); err != nil {
		t.Fatalf("replaceCoursesGuarded empty: %v", err)
	}
	got, err := st.ListCourses(ctx, "2026", "3")
	if err != nil || len(got) != 1 || got[0].ID != "c1" {
		t.Fatalf("expected cached course preserved, got %+v err=%v", got, err)
	}

	// Non-empty replacement updates normally
	updated := []domain.Course{{
		ID: "c2", Name: "软件工程", Code: "SE101", DayOfWeek: 2, StartSection: 3, EndSection: 4,
		XNM: "2026", XQM: "3",
	}}
	if err := replaceCoursesGuarded(ctx, st, "2026", "3", updated); err != nil {
		t.Fatalf("replaceCoursesGuarded non-empty: %v", err)
	}
	got, err = st.ListCourses(ctx, "2026", "3")
	if err != nil || len(got) != 1 || got[0].ID != "c2" {
		t.Fatalf("expected updated course c2, got %+v err=%v", got, err)
	}
}

func TestAuthHaltedCircuitBreaker(t *testing.T) {
	eng := NewEngine(nil, nil, nil, nil)
	if eng.AuthHalted() {
		t.Fatal("expected initial AuthHalted=false")
	}

	eng.SetAuthHalted(true)
	if !eng.AuthHalted() {
		t.Fatal("expected AuthHalted=true after SetAuthHalted(true)")
	}
	if _, active := eng.nextWait(); active {
		t.Fatal("expected scheduler halted when AuthHalted=true")
	}

	eng.SetAuthHalted(false)
	if eng.AuthHalted() {
		t.Fatal("expected AuthHalted=false after SetAuthHalted(false)")
	}
	if wait, active := eng.nextWait(); !active || wait != 30*time.Minute {
		t.Fatalf("expected scheduler active at 30m, got active=%v wait=%v", active, wait)
	}

	eng.recordOutcome(domain.SyncOutcome{AuthRequiresUserAction: true})
	if !eng.AuthHalted() {
		t.Fatal("expected AuthHalted=true on AuthRequiresUserAction")
	}
	if _, active := eng.nextWait(); active {
		t.Fatal("expected scheduler halted on AuthRequiresUserAction")
	}
	eng.ResetBackoff()
	if wait, active := eng.nextWait(); !active || wait != 30*time.Minute {
		t.Fatalf("expected scheduler resumed at 30m, got active=%v wait=%v", active, wait)
	}
}
