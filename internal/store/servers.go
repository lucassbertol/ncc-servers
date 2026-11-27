package store

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"ncc/internal/proto"
)

var (
	ErrNotFound    = errors.New("servidor não encontrado")
	ErrNameTaken   = errors.New("já existe um servidor com esse nome")
	ErrInvalidName = errors.New("o nome deve ter de 1 a 64 caracteres")
	ErrBadToken    = errors.New("código inválido")
)

const maxNameLength = 64

type Server struct {
	ID        int64
	Name      string
	CreatedAt time.Time
	LastSeen  *time.Time
	Latest    *proto.Sample
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	if n < 1 || n > maxNameLength || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return "", ErrInvalidName
	}
	return name, nil
}

// newSecret returns 32 random bytes in hexadecimal.
func newSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// hashSecret is enough for random 256-bit values; passwords use bcrypt.
func hashSecret(secret string) []byte {
	h := sha256.Sum256([]byte(secret))
	return h[:]
}

func nameError(err error) error {
	var e *sqlite.Error
	if errors.As(err, &e) && e.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return ErrNameTaken
	}
	return err
}

// CreateServer returns the new server and its code, which is not stored.
func (s *Store) CreateServer(name string, now time.Time) (Server, string, error) {
	name, err := cleanName(name)
	if err != nil {
		return Server{}, "", err
	}
	token, err := newSecret()
	if err != nil {
		return Server{}, "", err
	}
	res, err := s.db.Exec(`INSERT INTO servers (name, name_key, token_hash, created_at) VALUES (?, ?, ?, ?)`,
		name, strings.ToLower(name), hashSecret(token), now.Unix())
	if err != nil {
		return Server{}, "", nameError(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Server{}, "", err
	}
	server, err := s.GetServer(id)
	return server, token, err
}

const selectServer = `SELECT id, name, created_at, last_seen, latest FROM servers`

func scanServer(row interface{ Scan(...any) error }) (Server, error) {
	var v Server
	var created int64
	var seen sql.NullInt64
	var latest sql.NullString
	if err := row.Scan(&v.ID, &v.Name, &created, &seen, &latest); err != nil {
		return Server{}, err
	}
	v.CreatedAt = time.Unix(created, 0).UTC()
	if seen.Valid {
		t := time.Unix(seen.Int64, 0).UTC()
		v.LastSeen = &t
	}
	if latest.Valid {
		v.Latest = new(proto.Sample)
		if err := json.Unmarshal([]byte(latest.String), v.Latest); err != nil {
			return Server{}, err
		}
	}
	return v, nil
}

func (s *Store) ListServers() ([]Server, error) {
	rows, err := s.db.Query(selectServer + ` ORDER BY name_key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Server
	for rows.Next() {
		v, err := scanServer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) GetServer(id int64) (Server, error) {
	v, err := scanServer(s.db.QueryRow(selectServer+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Server{}, ErrNotFound
	}
	return v, err
}

// affected turns "no row matched" into ErrNotFound.
func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) RenameServer(id int64, name string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	res, err := s.db.Exec(`UPDATE servers SET name = ?, name_key = ? WHERE id = ?`, name, strings.ToLower(name), id)
	if err != nil {
		return nameError(err)
	}
	return affected(res, nil)
}

// RotateToken replaces the code; the previous one stops working.
func (s *Store) RotateToken(id int64) (string, error) {
	token, err := newSecret()
	if err != nil {
		return "", err
	}
	if err := affected(s.db.Exec(`UPDATE servers SET token_hash = ? WHERE id = ?`, hashSecret(token), id)); err != nil {
		return "", err
	}
	return token, nil
}

func (s *Store) DeleteServer(id int64) error {
	return affected(s.db.Exec(`DELETE FROM servers WHERE id = ?`, id))
}

func (s *Store) ServerIDByToken(token string) (int64, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM servers WHERE token_hash = ?`, hashSecret(token)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrBadToken
	}
	return id, err
}
