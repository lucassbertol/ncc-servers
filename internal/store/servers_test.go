package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)

func openTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func mustCreate(t *testing.T, s *Store, name string) (Server, string) {
	t.Helper()
	server, token, err := s.CreateServer(name, t0)
	if err != nil {
		t.Fatal(err)
	}
	return server, token
}

func TestCreateAndFindByToken(t *testing.T) {
	s := openTemp(t)
	server, token := mustCreate(t, s, "  web  ")
	if server.Name != "web" || server.LastSeen != nil || server.Latest != nil || !server.CreatedAt.Equal(t0) {
		t.Fatalf("server = %+v", server)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(token) {
		t.Fatalf("token = %q", token)
	}
	if id, err := s.ServerIDByToken(token); err != nil || id != server.ID {
		t.Fatalf("id %d err %v", id, err)
	}
	for _, bad := range []string{"", "nope", strings.Repeat("0", 64)} {
		if _, err := s.ServerIDByToken(bad); !errors.Is(err, ErrBadToken) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestTokenIsNotStored(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(filepath.Join(dir, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	_, token := mustCreate(t, s, "web")
	check := func() {
		files, _ := filepath.Glob(filepath.Join(dir, "*"))
		for _, f := range files {
			data, _ := os.ReadFile(f)
			if bytes.Contains(data, []byte(token)) {
				t.Errorf("token found in %s", f)
			}
			if info, _ := os.Stat(f); info.Mode().Perm()&0o077 != 0 {
				t.Errorf("%s readable by others: %v", f, info.Mode())
			}
		}
	}
	check() // including the write-ahead log
	s.Close()
	check()
}

func TestNames(t *testing.T) {
	s := openTemp(t)
	mustCreate(t, s, "Web")
	mustCreate(t, s, "Álvaro")
	for _, name := range []string{" web ", "WEB", "álvaro"} {
		if _, _, err := s.CreateServer(name, t0); !errors.Is(err, ErrNameTaken) {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", "   ", strings.Repeat("a", 65), "a\nb", "a\x00", "\xff"} {
		if _, _, err := s.CreateServer(name, t0); !errors.Is(err, ErrInvalidName) {
			t.Errorf("%q: %v", name, err)
		}
	}
	mustCreate(t, s, strings.Repeat("é", 64)) // the limit counts characters
}

func TestRenameListGet(t *testing.T) {
	s := openTemp(t)
	a, _ := mustCreate(t, s, "a")
	mustCreate(t, s, "b")
	if err := s.RenameServer(a.ID, "A"); err != nil { // only the case changes
		t.Fatal(err)
	}
	if err := s.RenameServer(a.ID, "B"); !errors.Is(err, ErrNameTaken) {
		t.Fatal(err)
	}
	if err := s.RenameServer(a.ID, " "); !errors.Is(err, ErrInvalidName) {
		t.Fatal(err)
	}
	if err := s.RenameServer(99, "z"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	got, err := s.GetServer(a.ID)
	if err != nil || got.Name != "A" {
		t.Fatalf("%+v %v", got, err)
	}
	all, err := s.ListServers()
	if err != nil || len(all) != 2 {
		t.Fatalf("%+v %v", all, err)
	}
}

func TestRotateAndDelete(t *testing.T) {
	s := openTemp(t)
	server, old := mustCreate(t, s, "web")
	fresh, err := s.RotateToken(server.ID)
	if err != nil || fresh == old {
		t.Fatal(fresh, err)
	}
	if _, err := s.ServerIDByToken(old); !errors.Is(err, ErrBadToken) {
		t.Fatal("old token still works:", err)
	}
	if err := s.DeleteServer(server.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ServerIDByToken(fresh); !errors.Is(err, ErrBadToken) {
		t.Fatal(err)
	}
	_, errGet := s.GetServer(server.ID)
	_, errRotate := s.RotateToken(server.ID)
	for _, err := range []error{errGet, errRotate, s.DeleteServer(server.ID)} {
		if !errors.Is(err, ErrNotFound) {
			t.Error(err)
		}
	}
	again, _ := mustCreate(t, s, "web")
	if again.ID == server.ID {
		t.Error("ids must not be reused")
	}
}

func TestReopenKeepsData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "odd ?#% name", "panel.db")
	os.MkdirAll(filepath.Dir(path), 0o700)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	_, token := mustCreate(t, s, "web")
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.ServerIDByToken(token); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("database not at the given path:", err)
	}
}
