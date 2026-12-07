package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSecrets(t *testing.T) {
	dir := t.TempDir()
	var logged []string
	logf := func(f string, a ...any) { logged = append(logged, f) }
	if loadSecrets(filepath.Join(dir, "missing"), logf) != nil || len(logged) != 1 || !strings.Contains(logged[0], "Telegram") {
		t.Fatal("missing key:", logged)
	}
	short := filepath.Join(dir, "short")
	os.WriteFile(short, []byte("abc"), 0o600)
	if loadSecrets(short, logf) != nil || len(logged) != 2 {
		t.Fatal("short key:", logged)
	}
	good := filepath.Join(dir, "good")
	os.WriteFile(good, bytes.Repeat([]byte{3}, 32), 0o600)
	if loadSecrets(good, logf) == nil || len(logged) != 2 {
		t.Fatal("good key:", logged)
	}
}
