// Package store keeps the panel data in SQLite.
package store

import (
	"database/sql"
	"errors"
	"net/url"
	"os"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type Store struct{ db *sql.DB }

var schema = []string{`
CREATE TABLE IF NOT EXISTS servers (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL,
	name_key   TEXT NOT NULL UNIQUE,
	token_hash BLOB NOT NULL UNIQUE,
	created_at INTEGER NOT NULL,
	last_seen  INTEGER,
	latest     TEXT
);`}

// Open opens or creates the database, readable only by its owner.
func Open(path string) (*Store, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	dsn := "file:" + (&url.URL{Path: path}).EscapedPath() +
		"?_txlock=immediate&_pragma=busy_timeout(15000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)" +
		// With WAL, NORMAL waits for the disk only at checkpoints, not on every
		// commit: slow disks stop holding everything up. A power loss may drop
		// the last few seconds of samples, never the database.
		"&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// Several connections, so that reading the screen never waits for a write:
	// WAL lets readers go on while one writer works. SQLite itself keeps the
	// writes one at a time.
	db.SetMaxOpenConns(8)
	if err := initialize(db); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

// initialize creates the schema. SQLite does not wait for the busy timeout
// while a new database switches to the write-ahead log, so when another process
// is opening it at the same time, this retries.
func initialize(db *sql.DB) error {
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, err := db.Exec(strings.Join(schema, "\n"))
		var e *sqlite.Error
		if !errors.As(err, &e) || e.Code()&0xff != sqlite3.SQLITE_BUSY || time.Now().After(deadline) {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (s *Store) Close() error { return s.db.Close() }
