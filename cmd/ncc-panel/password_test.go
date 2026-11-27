package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ncc/internal/store"
)

func TestCheckDataOwner(t *testing.T) {
	dir := t.TempDir()
	if err := checkDataOwner(dir, os.Getuid()); err != nil {
		t.Fatal(err)
	}
	err := checkDataOwner(dir, os.Getuid()+1)
	if err == nil || !strings.Contains(err.Error(), "sudo -u ncc-panel /usr/local/bin/ncc-panel set-password") {
		t.Fatalf("got %v", err)
	}
	if err := checkDataOwner(filepath.Join(dir, "missing"), os.Getuid()); err == nil {
		t.Fatal("missing directory: expected error")
	}
}

func TestSetPasswordFromPipe(t *testing.T) {
	dir := t.TempDir()
	if err := setPassword([]string{"--data", dir}, strings.NewReader("segredo-forte\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(filepath.Join(dir, databaseName))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if ok, _ := s.CheckPassword("segredo-forte"); !ok {
		t.Fatal("password not saved")
	}
	if err := setPassword([]string{"--data", dir}, strings.NewReader("curta\n"), io.Discard); err == nil {
		t.Fatal("weak password: expected error")
	}
	if err := setPassword([]string{"--data", dir}, strings.NewReader(""), io.Discard); err == nil {
		t.Fatal("no input: expected error")
	}
}
