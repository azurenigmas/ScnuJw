package vault

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestVaultRoundTripAndPersistence(t *testing.T) {
	dir := t.TempDir()
	v, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if v.HasCredentials() {
		t.Fatal("expected empty vault to have no credentials")
	}
	if err := v.SetStudentID("20240001"); err != nil {
		t.Fatal(err)
	}
	if err := v.SetStudentName("张三"); err != nil {
		t.Fatal(err)
	}
	if err := v.SetPassword("s3cr3t!Pass"); err != nil {
		t.Fatal(err)
	}
	if err := v.SetMoodleWsToken("0123456789abcdef0123456789abcdef"); err != nil {
		t.Fatal(err)
	}
	if err := v.SetCookieSnapshot(`[{"n":"JSESSIONID","v":"abc"}]`); err != nil {
		t.Fatal(err)
	}
	if err := v.Set("plugin.mcp.secret", []byte("tok-xyz")); err != nil {
		t.Fatal(err)
	}

	// Ensure plaintext secret is not stored in vault.bin.
	raw, err := os.ReadFile(filepath.Join(dir, dataFileName))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("s3cr3t!Pass")) {
		t.Fatal("vault.bin must not contain plaintext password")
	}

	v2, err := Open(dir)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if !v2.HasCredentials() {
		t.Fatal("expected HasCredentials after reopen")
	}
	if got := v2.StudentID(); got != "20240001" {
		t.Fatalf("StudentID = %q", got)
	}
	if got := v2.StudentName(); got != "张三" {
		t.Fatalf("StudentName = %q", got)
	}
	if got := v2.Password(); got != "s3cr3t!Pass" {
		t.Fatalf("Password = %q", got)
	}
	if got := v2.MoodleWsToken(); got != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("MoodleWsToken = %q", got)
	}
	gotPlugin, err := v2.Get("plugin.mcp.secret")
	if err != nil || string(gotPlugin) != "tok-xyz" {
		t.Fatalf("plugin secret = %q, err=%v", gotPlugin, err)
	}
	if !v2.Has("plugin.mcp.secret") {
		t.Fatal("expected Has to return true")
	}
	if err := v2.Delete("plugin.mcp.secret"); err != nil {
		t.Fatal(err)
	}
	if v2.Has("plugin.mcp.secret") {
		t.Fatal("expected key deleted")
	}
}

func TestVaultCorruptSelfHeal(t *testing.T) {
	dir := t.TempDir()
	v, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.SetPassword("initial-secret"); err != nil {
		t.Fatal(err)
	}

	// Corrupt vault.bin -> GCM tag verification fails, should self-heal to empty.
	binPath := filepath.Join(dir, dataFileName)
	raw, err := os.ReadFile(binPath)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 0xff
	if err := os.WriteFile(binPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	healed, err := Open(dir)
	if err != nil {
		t.Fatalf("Open after corrupt bin: %v", err)
	}
	if healed.Password() != "" {
		t.Fatalf("expected empty password after self-heal, got %q", healed.Password())
	}
	if err := healed.SetStudentID("20240002"); err != nil {
		t.Fatalf("write after heal: %v", err)
	}

	// Corrupt vault.key -> should regenerate key and self-heal to empty.
	keyPath := filepath.Join(dir, keyFileName)
	if err := os.WriteFile(keyPath, []byte("not-a-valid-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	healed2, err := Open(dir)
	if err != nil {
		t.Fatalf("Open after corrupt key: %v", err)
	}
	if healed2.StudentID() != "" {
		t.Fatalf("expected empty student id after key heal, got %q", healed2.StudentID())
	}
}

func TestVaultClearAndConcurrency(t *testing.T) {
	dir := t.TempDir()
	v, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	oldKey, err := os.ReadFile(filepath.Join(dir, keyFileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := v.SetStudentID("20249999"); err != nil {
		t.Fatal(err)
	}
	if err := v.SetPassword("supersecret"); err != nil {
		t.Fatal(err)
	}
	if err := v.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if v.HasCredentials() || v.StudentID() != "" || v.Password() != "" {
		t.Fatal("expected credentials cleared after Clear()")
	}
	newKey, err := os.ReadFile(filepath.Join(dir, keyFileName))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(oldKey, newKey) {
		// On non-Windows with deterministic magic prefix this should still differ because random key rotates.
		t.Fatal("expected master key rotated on Clear()")
	}

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			key := "k"
			if err := v.Set(key, []byte{byte(n)}); err != nil {
				t.Errorf("Set %d: %v", n, err)
			}
		}(i)
	}
	wg.Wait()
	if !v.Has("k") {
		t.Fatal("expected key k present after concurrent writes")
	}
}
