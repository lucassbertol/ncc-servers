package store

import (
	"errors"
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
	if !valid(t, s, id, t0.Add(6*24*time.Hour)) {
		t.Error("valid at 6 days")
	}
	if valid(t, s, id, t0.Add(7*24*time.Hour+time.Second)) {
		t.Error("expired after 7 days")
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

func TestMaintainDeletesExpiredSessions(t *testing.T) {
	s := openTemp(t)
	s.CreateSession(t0)
	s.CreateSession(t0.Add(5 * 24 * time.Hour))
	if err := s.Maintain(t0.Add(8 * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "sessions"); n != 1 {
		t.Fatalf("sessions = %d", n)
	}
}
