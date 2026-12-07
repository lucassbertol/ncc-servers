package store

import "database/sql"

func init() {
	schema = append(schema, `
CREATE TABLE IF NOT EXISTS alert_rules (
	server_id INTEGER NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
	item TEXT NOT NULL, enabled INTEGER NOT NULL, threshold REAL NOT NULL,
	after_s INTEGER NOT NULL, remind_s INTEGER NOT NULL,
	PRIMARY KEY (server_id, item)
);
CREATE TABLE IF NOT EXISTS alert_state (
	server_id INTEGER NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
	item TEXT NOT NULL, data TEXT NOT NULL,
	PRIMARY KEY (server_id, item)
);`)
}

// AlertRule is the alert setting of one item of a server. Items without a
// stored rule use the defaults of the alerts package.
type AlertRule struct {
	Item      string
	Enabled   bool
	Threshold float64
	AfterS    int // seconds above the limit before alerting
	RemindS   int // seconds between reminders; 0 means never
}

func scanRules(rows *sql.Rows) (map[int64][]AlertRule, error) {
	out := map[int64][]AlertRule{}
	err := each(rows, func() error {
		var id int64
		var r AlertRule
		if err := rows.Scan(&id, &r.Item, &r.Enabled, &r.Threshold, &r.AfterS, &r.RemindS); err != nil {
			return err
		}
		out[id] = append(out[id], r)
		return nil
	})
	return out, err
}

const selectRules = `SELECT server_id, item, enabled, threshold, after_s, remind_s FROM alert_rules`

func (s *Store) AlertRules(id int64) ([]AlertRule, error) {
	rows, err := s.db.Query(selectRules+` WHERE server_id = ? ORDER BY item`, id)
	if err != nil {
		return nil, err
	}
	all, err := scanRules(rows)
	return all[id], err
}

func (s *Store) AllAlertRules() (map[int64][]AlertRule, error) {
	rows, err := s.db.Query(selectRules + ` ORDER BY server_id, item`)
	if err != nil {
		return nil, err
	}
	return scanRules(rows)
}

// SetAlertRules saves the given rules; rules of other items are kept.
func (s *Store) SetAlertRules(id int64, rules []AlertRule) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM servers WHERE id = ?`, id).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return ErrNotFound
	}
	for _, r := range rules {
		if _, err := tx.Exec(`INSERT INTO alert_rules (server_id, item, enabled, threshold, after_s, remind_s)
			VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (server_id, item) DO UPDATE SET
			enabled = excluded.enabled, threshold = excluded.threshold,
			after_s = excluded.after_s, remind_s = excluded.remind_s`,
			id, r.Item, r.Enabled, r.Threshold, r.AfterS, r.RemindS); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func scanStates(rows *sql.Rows) (map[int64]map[string]string, error) {
	out := map[int64]map[string]string{}
	err := each(rows, func() error {
		var id int64
		var item, data string
		if err := rows.Scan(&id, &item, &data); err != nil {
			return err
		}
		if out[id] == nil {
			out[id] = map[string]string{}
		}
		out[id][item] = data
		return nil
	})
	return out, err
}

// AlertStates is the remembered state of each alert of a server, as saved by
// the alerts package.
func (s *Store) AlertStates(id int64) (map[string]string, error) {
	rows, err := s.db.Query(`SELECT server_id, item, data FROM alert_state WHERE server_id = ?`, id)
	if err != nil {
		return nil, err
	}
	all, err := scanStates(rows)
	return all[id], err
}

func (s *Store) AllAlertStates() (map[int64]map[string]string, error) {
	rows, err := s.db.Query(`SELECT server_id, item, data FROM alert_state`)
	if err != nil {
		return nil, err
	}
	return scanStates(rows)
}

// SaveAlertState ignores servers removed meanwhile.
func (s *Store) SaveAlertState(id int64, item, data string) error {
	_, err := s.db.Exec(`INSERT INTO alert_state (server_id, item, data)
		SELECT ?, ?, ? WHERE EXISTS (SELECT 1 FROM servers WHERE id = ?)
		ON CONFLICT (server_id, item) DO UPDATE SET data = excluded.data`, id, item, data, id)
	return err
}

func (s *Store) DeleteAlertState(id int64, item string) error {
	_, err := s.db.Exec(`DELETE FROM alert_state WHERE server_id = ? AND item = ?`, id, item)
	return err
}
