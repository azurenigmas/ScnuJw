//go:build !windows

package vault

import (
	"bytes"
	"errors"
	"os"
)

var nonWindowsMagic = []byte("SCNUJW-RAW-KEY1:")

func protectKey(plain []byte) ([]byte, error) {
	out := make([]byte, len(nonWindowsMagic)+len(plain))
	copy(out, nonWindowsMagic)
	copy(out[len(nonWindowsMagic):], plain)
	return out, nil
}

func unprotectKey(cipherText []byte) ([]byte, error) {
	if !bytes.HasPrefix(cipherText, nonWindowsMagic) {
		return nil, errors.New("vault: invalid key envelope")
	}
	key := make([]byte, len(cipherText)-len(nonWindowsMagic))
	copy(key, cipherText[len(nonWindowsMagic):])
	return key, nil
}

func lockFile(_ *os.File) error   { return nil }
func unlockFile(_ *os.File) error { return nil }
