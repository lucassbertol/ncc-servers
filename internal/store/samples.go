package store

import (
	"encoding/json"
	"time"

	"ncc/internal/proto"
)

const (
	rawRetention     = 24 * time.Hour
	summaryRetention = 30 * 24 * time.Hour
	blockSeconds     = 300
)

func init() {
	schema = append(schema, `
CREATE TABLE IF NOT EXISTS samples_raw (
	server_id INTEGER NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
	ts INTEGER NOT NULL, cpu REAL, mem REAL, swap REAL, rx REAL, tx REAL
);
CREATE INDEX IF NOT EXISTS samples_raw_server ON samples_raw (server_id, ts);
CREATE INDEX IF NOT EXISTS samples_raw_ts ON samples_raw (ts);
CREATE TABLE IF NOT EXISTS disks_raw (
	server_id INTEGER NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
	ts INTEGER NOT NULL, mount TEXT NOT NULL, used REAL NOT NULL
);
CREATE INDEX IF NOT EXISTS disks_raw_server ON disks_raw (server_id, ts);
CREATE INDEX IF NOT EXISTS disks_raw_ts ON disks_raw (ts);
CREATE TABLE IF NOT EXISTS samples_5m (
	server_id INTEGER NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
	ts INTEGER NOT NULL,
	cpu REAL, cpu_max REAL, mem REAL, mem_max REAL, swap REAL, swap_max REAL,
	rx REAL, rx_max REAL, tx REAL, tx_max REAL,
	PRIMARY KEY (server_id, ts)
);
CREATE INDEX IF NOT EXISTS samples_5m_ts ON samples_5m (ts);
CREATE TABLE IF NOT EXISTS disks_5m (
	server_id INTEGER NOT NULL REFERENCES servers(id) ON DELETE CASCADE,
	ts INTEGER NOT NULL, mount TEXT NOT NULL, used REAL, used_max REAL,
	PRIMARY KEY (server_id, ts, mount)
);
CREATE INDEX IF NOT EXISTS disks_5m_ts ON disks_5m (ts);`)
}

func percent(used, total uint64) *float64 {
	if total == 0 {
		return nil
	}
	p := float64(used) / float64(total) * 100
	return &p
}

// AddSample records a sample received at the given moment.
func (s *Store) AddSample(id int64, at time.Time, sample proto.Sample) error {
	latest, err := json.Marshal(sample)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	ts := at.Unix()
	if err := affected(tx.Exec(`UPDATE servers SET last_seen = ?, latest = ? WHERE id = ?`, ts, string(latest), id)); err != nil {
		return err
	}
	var mem, swap, rx, txRate *float64
	if m := sample.Memory; m != nil {
		mem, swap = percent(m.Used, m.Total), percent(m.SwapUsed, m.SwapTotal)
	}
	if n := sample.Net; n != nil {
		rx, txRate = &n.RxBps, &n.TxBps
	}
	if _, err := tx.Exec(`INSERT INTO samples_raw (server_id, ts, cpu, mem, swap, rx, tx) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, ts, sample.CPUPercent, mem, swap, rx, txRate); err != nil {
		return err
	}
	for _, d := range sample.Disks {
		if p := percent(d.Used, d.Total); p != nil {
			if _, err := tx.Exec(`INSERT INTO disks_raw (server_id, ts, mount, used) VALUES (?, ?, ?, ?)`,
				id, ts, d.Mount, *p); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// Maintain summarizes the closed 5 minute blocks and then deletes expired
// data. Existing summaries are never recomputed, because part of their raw
// samples may be gone already.
func (s *Store) Maintain(now time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	end := now.Unix() / blockSeconds * blockSeconds
	// Everything before the newest summary is done. The one hour margin
	// tolerates adjustments of the clock.
	var newest int64
	if err := tx.QueryRow(`SELECT COALESCE(MAX(ts), 0) FROM samples_5m`).Scan(&newest); err != nil {
		return err
	}
	from := min(newest, end-3600)
	statements := []struct {
		query string
		args  []any
	}{
		{`INSERT OR IGNORE INTO samples_5m
			SELECT server_id, ts / 300 * 300, AVG(cpu), MAX(cpu), AVG(mem), MAX(mem),
				AVG(swap), MAX(swap), AVG(rx), MAX(rx), AVG(tx), MAX(tx)
			FROM samples_raw WHERE ts >= ? AND ts < ? GROUP BY 1, 2`, []any{from, end}},
		{`INSERT OR IGNORE INTO disks_5m
			SELECT server_id, ts / 300 * 300, mount, AVG(used), MAX(used)
			FROM disks_raw WHERE ts >= ? AND ts < ? GROUP BY 1, 2, 3`, []any{from, end}},
		{`DELETE FROM samples_raw WHERE ts < ?`, []any{now.Add(-rawRetention).Unix()}},
		{`DELETE FROM disks_raw WHERE ts < ?`, []any{now.Add(-rawRetention).Unix()}},
		{`DELETE FROM samples_5m WHERE ts < ?`, []any{now.Add(-summaryRetention).Unix()}},
		{`DELETE FROM disks_5m WHERE ts < ?`, []any{now.Add(-summaryRetention).Unix()}},
		{`DELETE FROM sessions WHERE expires_at <= ?`, []any{now.Unix()}},
	}
	for _, st := range statements {
		if _, err := tx.Exec(st.query, st.args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}
