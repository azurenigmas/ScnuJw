package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/azurenigmas/scnujw/desktop/internal/plugin"
)

const (
	keyFileName  = "vault.key"
	dataFileName = "vault.bin"
	lockFileName = "vault.lock"
	gcmNonceSize = 12
	masterKeyLen = 32
	vaultAAD     = "scnujw-vault-v1"

	KeyStudentID      = "student_id"
	KeyStudentName    = "student_name"
	KeyPassword       = "password"
	KeyMoodleWsToken  = "moodle_ws_token"
	KeyCookieSnapshot = "cookie_snapshot"
)

var _ plugin.Vault = (*Vault)(nil)

// Vault stores sensitive credentials and plugin secrets encrypted with AES-256-GCM.
// On Windows the 32-byte master key is protected by DPAPI (CurrentUser + entropy).
type Vault struct {
	mu      sync.Mutex
	dir     string
	keyPath string
	binPath string
	lckPath string
	key     []byte
	data    map[string][]byte
}

// Open opens (or initializes) an encrypted vault inside dir.
// If vault.key or vault.bin is corrupted or fails GCM verification, it self-heals to an empty vault.
func Open(dir string) (*Vault, error) {
	if dir == "" {
		return nil, errors.New("vault: directory is empty")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("vault: mkdir: %w", err)
	}
	v := &Vault{
		dir:     dir,
		keyPath: filepath.Join(dir, keyFileName),
		binPath: filepath.Join(dir, dataFileName),
		lckPath: filepath.Join(dir, lockFileName),
		data:    make(map[string][]byte),
	}
	if err := v.withFileLock(func() error {
		return v.loadOrHealLocked()
	}); err != nil {
		return nil, err
	}
	return v, nil
}

func (v *Vault) withFileLock(fn func() error) error {
	f, err := os.OpenFile(v.lckPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("vault: open lock: %w", err)
	}
	defer f.Close()
	if err := lockFile(f); err != nil {
		return fmt.Errorf("vault: lock: %w", err)
	}
	defer func() { _ = unlockFile(f) }()
	return fn()
}

func (v *Vault) loadOrHealLocked() error {
	key, err := v.readKey()
	if err != nil {
		// Key missing or corrupted: regenerate master key and reset vault to empty.
		key, err = v.resetKeyLocked()
		if err != nil {
			return err
		}
		v.key = key
		v.data = make(map[string][]byte)
		return v.saveLocked()
	}
	v.key = key

	raw, err := os.ReadFile(v.binPath)
	if err != nil {
		if os.IsNotExist(err) {
			v.data = make(map[string][]byte)
			return nil
		}
		v.data = make(map[string][]byte)
		return v.saveLocked()
	}
	if len(raw) == 0 {
		v.data = make(map[string][]byte)
		return nil
	}
	plain, err := decryptAESGCM(v.key, raw, []byte(vaultAAD))
	if err != nil {
		// GCM auth failure or truncation: self-heal to empty vault.
		v.data = make(map[string][]byte)
		return v.saveLocked()
	}
	var m map[string][]byte
	if err := json.Unmarshal(plain, &m); err != nil || m == nil {
		v.data = make(map[string][]byte)
		return v.saveLocked()
	}
	v.data = m
	return nil
}

func (v *Vault) readKey() ([]byte, error) {
	wrapped, err := os.ReadFile(v.keyPath)
	if err != nil {
		return nil, err
	}
	key, err := unprotectKey(wrapped)
	if err != nil {
		return nil, err
	}
	if len(key) != masterKeyLen {
		return nil, fmt.Errorf("vault: unexpected key length %d", len(key))
	}
	return key, nil
}

func (v *Vault) resetKeyLocked() ([]byte, error) {
	key := make([]byte, masterKeyLen)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		return nil, fmt.Errorf("vault: generate key: %w", err)
	}
	wrapped, err := protectKey(key)
	if err != nil {
		return nil, err
	}
	if err := writeFileAtomic(v.keyPath, wrapped, 0o600); err != nil {
		return nil, fmt.Errorf("vault: write key: %w", err)
	}
	return key, nil
}

func (v *Vault) saveLocked() error {
	plain, err := json.Marshal(v.data)
	if err != nil {
		return fmt.Errorf("vault: marshal: %w", err)
	}
	defer zeroBytes(plain)
	ct, err := encryptAESGCM(v.key, plain, []byte(vaultAAD))
	if err != nil {
		return fmt.Errorf("vault: encrypt: %w", err)
	}
	if err := writeFileAtomic(v.binPath, ct, 0o600); err != nil {
		return fmt.Errorf("vault: write data: %w", err)
	}
	return nil
}

// Get returns a copy of the stored value for key, or nil if absent.
func (v *Vault) Get(key string) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	val, ok := v.data[key]
	if !ok {
		return nil, nil
	}
	cp := make([]byte, len(val))
	copy(cp, val)
	return cp, nil
}

// Set stores value under key and persists the encrypted vault to disk.
func (v *Vault) Set(key string, value []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	cp := make([]byte, len(value))
	copy(cp, value)
	old, hadOld := v.data[key]
	v.data[key] = cp
	err := v.withFileLock(v.saveLocked)
	if err != nil {
		zeroBytes(cp)
		if hadOld {
			v.data[key] = old
		} else {
			delete(v.data, key)
		}
		return err
	}
	if hadOld {
		zeroBytes(old)
	}
	return nil
}

// Delete removes key from the vault and persists the change.
func (v *Vault) Delete(key string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	old, ok := v.data[key]
	if !ok {
		return nil
	}
	delete(v.data, key)
	if err := v.withFileLock(v.saveLocked); err != nil {
		v.data[key] = old
		return err
	}
	zeroBytes(old)
	return nil
}

// Has reports whether key exists in the vault with a non-empty value.
func (v *Vault) Has(key string) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	val, ok := v.data[key]
	return ok && len(val) > 0
}

// Clear wipes all secrets from memory, overwrites vault.bin and vault.key with zeros,
// removes them, and rotates to a fresh empty vault.
func (v *Vault) Clear() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	for k, val := range v.data {
		zeroBytes(val)
		delete(v.data, k)
	}
	zeroBytes(v.key)
	v.key = nil
	return v.withFileLock(func() error {
		wipeFile(v.binPath)
		wipeFile(v.keyPath)
		key, err := v.resetKeyLocked()
		if err != nil {
			return err
		}
		v.key = key
		v.data = make(map[string][]byte)
		return v.saveLocked()
	})
}

func (v *Vault) getString(key string) string {
	b, err := v.Get(key)
	if err != nil || len(b) == 0 {
		return ""
	}
	return string(b)
}

func (v *Vault) setString(key, val string) error {
	if val == "" {
		return v.Delete(key)
	}
	return v.Set(key, []byte(val))
}

func (v *Vault) StudentID() string                  { return v.getString(KeyStudentID) }
func (v *Vault) SetStudentID(id string) error       { return v.setString(KeyStudentID, id) }
func (v *Vault) StudentName() string                { return v.getString(KeyStudentName) }
func (v *Vault) SetStudentName(name string) error   { return v.setString(KeyStudentName, name) }
func (v *Vault) Password() string                   { return v.getString(KeyPassword) }
func (v *Vault) SetPassword(pw string) error        { return v.setString(KeyPassword, pw) }
func (v *Vault) MoodleWsToken() string              { return v.getString(KeyMoodleWsToken) }
func (v *Vault) SetMoodleWsToken(tok string) error  { return v.setString(KeyMoodleWsToken, tok) }
func (v *Vault) CookieSnapshot() string              { return v.getString(KeyCookieSnapshot) }
func (v *Vault) SetCookieSnapshot(snap string) error { return v.setString(KeyCookieSnapshot, snap) }

// HasCredentials reports whether both StudentID and Password are present.
func (v *Vault) HasCredentials() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.data[KeyStudentID]) > 0 && len(v.data[KeyPassword]) > 0
}

func encryptAESGCM(key, plaintext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcmNonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	sealed := gcm.Seal(nonce, nonce, plaintext, aad)
	return sealed, nil
}

func decryptAESGCM(key, ciphertext, aad []byte) ([]byte, error) {
	if len(ciphertext) < gcmNonceSize {
		return nil, errors.New("vault: ciphertext too short")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := ciphertext[:gcmNonceSize]
	ct := ciphertext[gcmNonceSize:]
	return gcm.Open(nil, nonce, ct, aad)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".vault-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func wipeFile(path string) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		_ = os.Remove(path)
		return
	}
	if f, err := os.OpenFile(path, os.O_WRONLY, 0o600); err == nil {
		n := info.Size()
		if n > 0 {
			zeros := make([]byte, min(n, 64*1024))
			for written := int64(0); written < n; {
				chunk := int64(len(zeros))
				if n-written < chunk {
					chunk = n - written
				}
				w, werr := f.Write(zeros[:chunk])
				if werr != nil {
					break
				}
				written += int64(w)
			}
			_ = f.Sync()
		}
		_ = f.Close()
	}
	_ = os.Remove(path)
}

func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
