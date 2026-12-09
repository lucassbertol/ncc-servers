package store

import (
	"testing"
	"time"
)

// A slow disk makes a write take long. The screen must still be read while
// a write is in progress.
func TestReadsDoNotWaitForWrites(t *testing.T) {
	s := openTemp(t)
	mustCreate(t, s, "web")
	tx, err := s.db.Begin() // a write in progress
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE servers SET last_seen = 1`); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.ListServers()
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("reading waited for the write to finish")
	}
}

// In WAL mode, NORMAL does not wait for the disk on every commit; a crash
// may lose only the last commits, never the database.
func TestCommitsDoNotSyncTheDisk(t *testing.T) {
	s := openTemp(t)
	var level int
	for range 3 { // every connection of the pool
		if err := s.db.QueryRow(`PRAGMA synchronous`).Scan(&level); err != nil {
			t.Fatal(err)
		}
		if level != 1 {
			t.Fatalf("synchronous = %d, want 1 (NORMAL)", level)
		}
	}
}
