package store

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	s := openTemp(t)
	if has, err := s.HasPassword(); err != nil || has {
		t.Fatal(has, err)
	}
	if ok, err := s.CheckPassword("anything1"); err != nil || ok {
		t.Fatal("no password set:", ok, err)
	}
	for _, weak := range []string{"", "1234567", strings.Repeat("a", 73)} {
		if err := s.SetPassword(weak); !errors.Is(err, ErrWeakPassword) {
			t.Errorf("%d bytes: %v", len(weak), err)
		}
	}
	for _, good := range []string{"12345678", strings.Repeat("a", 72), "correct horse"} {
		if err := s.SetPassword(good); err != nil {
			t.Fatal(err)
		}
		if ok, err := s.CheckPassword(good); err != nil || !ok {
			t.Fatal(ok, err)
		}
	}
	if ok, _ := s.CheckPassword("correct horsf"); ok {
		t.Fatal("wrong password accepted")
	}
	if has, _ := s.HasPassword(); !has {
		t.Fatal("password should exist")
	}
	var stored string
	s.db.QueryRow(`SELECT value FROM settings WHERE key = 'password'`).Scan(&stored)
	if !strings.HasPrefix(stored, "$2") {
		t.Fatalf("not a bcrypt hash: %q", stored)
	}
}

func valid(t *testing.T, s *Store, id string, now time.Time) bool {
	t.Helper()
	ok, err := s.ValidSession(id, now)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestSessions(t *testing.T) {
	s := openTemp(t)
	s.SetPassword("12345678")
	id, err := s.CreateSession(t0)
	if err != nil {
		t.Fatal(err)
	}
	if valid(t, s, id, t0.Add(SessionIdle+time.Second)) {
		t.Error("an unused session expires after 30 days")
	}
	if valid(t, s, "", t0) || valid(t, s, "nope", t0) {
		t.Error("unknown session accepted")
	}
	other, _ := s.CreateSession(t0)
	if err := s.DeleteSession(id); err != nil {
		t.Fatal(err)
	}
	if valid(t, s, id, t0) || !valid(t, s, other, t0) {
		t.Error("only the deleted session ends")
	}
	if err := s.SetPassword("87654321"); err != nil {
		t.Fatal(err)
	}
	if valid(t, s, other, t0) {
		t.Error("a new password ends every session")
	}
}

func TestSessionRenewsWithUse(t *testing.T) {
	s := openTemp(t)
	id, _ := s.CreateSession(t0)
	day := 24 * time.Hour
	for _, d := range []time.Duration{29, 58, 87} {
		if !valid(t, s, id, t0.Add(d*day)) {
			t.Fatalf("used session expired on day %d", d)
		}
	}
	if valid(t, s, id, t0.Add(118*day)) {
		t.Error("expires 30 days after the last use")
	}
}

func TestSessionSurvivesReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "panel.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := s.CreateSession(t0)
	s.Close()
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !valid(t, s, id, t0.Add(time.Hour)) {
		t.Error("a restart of the panel must not end the session")
	}
}

func TestMaintainDeletesExpiredSessions(t *testing.T) {
	s := openTemp(t)
	s.CreateSession(t0)
	s.CreateSession(t0.Add(20 * 24 * time.Hour))
	if err := s.Maintain(t0.Add(31 * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "sessions"); n != 1 {
		t.Fatalf("sessions = %d", n)
	}
}

// Cookies from the time of plain HTTP crossed the network in the clear.
func TestEndInsecureSessionsRunsOnce(t *testing.T) {
	s := openTemp(t)
	s.SetPassword("12345678")
	old, _ := s.CreateSession(t0)
	if err := s.EndInsecureSessions(); err != nil {
		t.Fatal(err)
	}
	if valid(t, s, old, t0) {
		t.Error("the old session must end")
	}
	fresh, _ := s.CreateSession(t0)
	if err := s.EndInsecureSessions(); err != nil {
		t.Fatal(err)
	}
	if !valid(t, s, fresh, t0) {
		t.Error("only the first time")
	}
	if ok, _ := s.CheckPassword("12345678"); !ok {
		t.Error("the password is kept")
	}
}

func TestSettings(t *testing.T) {
	s := openTemp(t)
	if _, ok, err := s.Setting("telegram"); ok || err != nil {
		t.Fatal(ok, err)
	}
	s.SetSetting("telegram", "a")
	s.SetSetting("telegram", "b")
	if v, ok, _ := s.Setting("telegram"); !ok || v != "b" {
		t.Fatal(v, ok)
	}
	if err := s.DeleteSetting("telegram"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Setting("telegram"); ok {
		t.Fatal("deleted setting still there")
	}
	if err := s.DeleteSetting("telegram"); err != nil {
		t.Fatal("deleting twice must not fail")
	}
}
