package store

import (
	"database/sql"
	"errors"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var ErrWeakPassword = errors.New("a senha deve ter de 8 a 72 bytes")

// SessionIdle is how long an unused login is kept. The browser holds it only
// while it is open.
const SessionIdle = 30 * 24 * time.Hour

func init() {
	schema = append(schema, `
CREATE TABLE IF NOT EXISTS settings (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS sessions (hash BLOB PRIMARY KEY, expires_at INTEGER NOT NULL);`)
}

// EndInsecureSessions ends, only once, the logins made while the panel spoke
// plain HTTP.
func (s *Store) EndInsecureSessions() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT OR IGNORE INTO settings (key, value) VALUES ('https', '1')`)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM sessions`); err != nil {
		return err
	}
	return tx.Commit()
}

// Setting reads a value of the settings table.
func (s *Store) Setting(key string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

func (s *Store) DeleteSetting(key string) error {
	_, err := s.db.Exec(`DELETE FROM settings WHERE key = ?`, key)
	return err
}

func (s *Store) passwordHash() ([]byte, error) {
	var hash string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'password'`).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return []byte(hash), err
}

func (s *Store) HasPassword() (bool, error) {
	hash, err := s.passwordHash()
	return hash != nil, err
}

// SetPassword replaces the administrator password and ends every session.
func (s *Store) SetPassword(plain string) error {
	if len(plain) < 8 || len(plain) > 72 {
		return ErrWeakPassword
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('password', ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, string(hash)); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM sessions`); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CheckPassword(plain string) (bool, error) {
	hash, err := s.passwordHash()
	if err != nil || hash == nil {
		return false, err
	}
	err = bcrypt.CompareHashAndPassword(hash, []byte(plain))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return false, nil
	}
	return err == nil, err
}

// CreateSession returns a new session identifier; only its hash is stored.
func (s *Store) CreateSession(now time.Time) (string, error) {
	id, err := newSecret()
	if err != nil {
		return "", err
	}
	_, err = s.db.Exec(`INSERT INTO sessions (hash, expires_at) VALUES (?, ?)`,
		hashSecret(id), now.Add(SessionIdle).Unix())
	return id, err
}

// ValidSession reports whether the session exists and renews it.
func (s *Store) ValidSession(id string, now time.Time) (bool, error) {
	hash := hashSecret(id)
	var expires int64
	err := s.db.QueryRow(`SELECT expires_at FROM sessions WHERE hash = ? AND expires_at > ?`,
		hash, now.Unix()).Scan(&expires)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Written at most once an hour: the wall asks every few seconds.
	if renewed := now.Add(SessionIdle).Unix(); renewed-expires >= int64(time.Hour/time.Second) {
		if _, err := s.db.Exec(`UPDATE sessions SET expires_at = ? WHERE hash = ?`, renewed, hash); err != nil {
			return false, err
		}
	}
	return true, nil
}

func (s *Store) DeleteSession(id string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE hash = ?`, hashSecret(id))
	return err
}
