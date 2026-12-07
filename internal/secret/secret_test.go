package secret

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func keyFile(t *testing.T, content []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "secret.key")
	if err := os.WriteFile(p, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSealOpen(t *testing.T) {
	b, err := Load(keyFile(t, bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	a, _ := b.Seal([]byte("token secreto"), []byte("telegram"))
	c, _ := b.Seal([]byte("token secreto"), []byte("telegram"))
	if bytes.Equal(a, c) || bytes.Contains(a, []byte("secreto")) {
		t.Fatal("each seal must differ and hide the text")
	}
	got, err := b.Open(a, []byte("telegram"))
	if err != nil || string(got) != "token secreto" {
		t.Fatal(string(got), err)
	}
	if _, err := b.Open(a, []byte("outro")); err == nil {
		t.Error("wrong purpose accepted")
	}
	a[len(a)-1] ^= 1
	if _, err := b.Open(a, []byte("telegram")); err == nil {
		t.Error("tampered data accepted")
	}
	if _, err := b.Open([]byte{1, 2}, nil); err == nil {
		t.Error("short data accepted")
	}
}

func TestOtherKeyCannotOpen(t *testing.T) {
	b1, _ := Load(keyFile(t, bytes.Repeat([]byte{1}, 32)))
	b2, _ := Load(keyFile(t, bytes.Repeat([]byte{2}, 32)))
	sealed, _ := b1.Seal([]byte("x"), nil)
	if _, err := b2.Open(sealed, nil); err == nil {
		t.Fatal("another key opened it")
	}
}

func TestLoadRejects(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "missing")); err == nil || !os.IsNotExist(err) {
		t.Errorf("missing: %v", err)
	}
	for _, size := range []int{0, 31, 33, 64} {
		if _, err := Load(keyFile(t, make([]byte, size))); err == nil {
			t.Errorf("%d bytes accepted", size)
		}
	}
}
