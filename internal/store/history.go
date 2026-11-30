package store

import (
	"database/sql"
	"errors"
	"time"
)

var ErrBadRange = errors.New("período inválido")

// Series is the history of a server on a regular grid; nil means no data.
type Series struct {
	T     []int64               `json:"t"` // Unix seconds
	CPU   []*float64            `json:"cpu"`
	Mem   []*float64            `json:"mem"`
	Swap  []*float64            `json:"swap"`
	Rx    []*float64            `json:"rx"`
	Tx    []*float64            `json:"tx"`
	Disks map[string][]*float64 `json:"disks"`
}

type period struct {
	span, step     int64
	samples, disks string // tables
}

var periods = map[string]period{
	"1h":  {3600, 10, "samples_raw", "disks_raw"},
	"6h":  {6 * 3600, 60, "samples_raw", "disks_raw"},
	"24h": {24 * 3600, 300, "samples_raw", "disks_raw"},
	"7d":  {7 * 86400, 900, "samples_5m", "disks_5m"},
	"30d": {30 * 86400, 3600, "samples_5m", "disks_5m"},
}

func (s *Store) History(id int64, rng string, now time.Time) (Series, error) {
	p, ok := periods[rng]
	if !ok {
		return Series{}, ErrBadRange
	}
	if _, err := s.GetServer(id); err != nil {
		return Series{}, err
	}
	n := int(p.span / p.step)
	end := now.Unix() / p.step * p.step
	start := end - p.span + p.step
	h := Series{T: make([]int64, n), Disks: map[string][]*float64{}}
	for i := range h.T {
		h.T[i] = start + int64(i)*p.step
	}
	columns := []*[]*float64{&h.CPU, &h.Mem, &h.Swap, &h.Rx, &h.Tx}
	for _, c := range columns {
		*c = make([]*float64, n)
	}

	rows, err := s.db.Query(`SELECT ts / ?1 * ?1 AS bucket, AVG(cpu), AVG(mem), AVG(swap), AVG(rx), AVG(tx)
		FROM `+p.samples+` WHERE server_id = ?2 AND ts >= ?3 AND ts < ?4 GROUP BY bucket`,
		p.step, id, start, end+p.step)
	if err != nil {
		return Series{}, err
	}
	err = each(rows, func() error {
		var bucket int64
		var v [5]*float64
		if err := rows.Scan(&bucket, &v[0], &v[1], &v[2], &v[3], &v[4]); err != nil {
			return err
		}
		for i, c := range columns {
			(*c)[(bucket-start)/p.step] = v[i]
		}
		return nil
	})
	if err != nil {
		return Series{}, err
	}

	rows, err = s.db.Query(`SELECT ts / ?1 * ?1 AS bucket, mount, AVG(used)
		FROM `+p.disks+` WHERE server_id = ?2 AND ts >= ?3 AND ts < ?4 GROUP BY bucket, mount`,
		p.step, id, start, end+p.step)
	if err != nil {
		return Series{}, err
	}
	err = each(rows, func() error {
		var bucket int64
		var mount string
		var used *float64
		if err := rows.Scan(&bucket, &mount, &used); err != nil {
			return err
		}
		if h.Disks[mount] == nil {
			h.Disks[mount] = make([]*float64, n)
		}
		h.Disks[mount][(bucket-start)/p.step] = used
		return nil
	})
	if err != nil {
		return Series{}, err
	}

	if p.step == 10 { // same as the sampling interval, so jitter leaves holes
		for _, c := range columns {
			fillSingleHoles(*c)
		}
		for _, d := range h.Disks {
			fillSingleHoles(d)
		}
	}
	return h, nil
}

// RecentPoints is one point per minute of the last hour.
const RecentPoints = 60

// RecentCPU is the average CPU of each minute of the last hour, oldest first,
// for every server that has samples in it.
func (s *Store) RecentCPU(now time.Time) (map[int64][]*float64, error) {
	start := (now.Unix()/60 - RecentPoints + 1) * 60
	rows, err := s.db.Query(`SELECT server_id, ts / 60 * 60 AS minute, AVG(cpu)
		FROM samples_raw WHERE ts >= ? AND ts < ? GROUP BY server_id, minute`,
		start, start+RecentPoints*60)
	if err != nil {
		return nil, err
	}
	out := map[int64][]*float64{}
	err = each(rows, func() error {
		var id, minute int64
		var cpu *float64
		if err := rows.Scan(&id, &minute, &cpu); err != nil {
			return err
		}
		if out[id] == nil {
			out[id] = make([]*float64, RecentPoints)
		}
		out[id][(minute-start)/60] = cpu
		return nil
	})
	return out, err
}

func each(rows *sql.Rows, f func() error) error {
	defer rows.Close()
	for rows.Next() {
		if err := f(); err != nil {
			return err
		}
	}
	return rows.Err()
}

// fillSingleHoles repeats the previous value where exactly one point is missing.
func fillSingleHoles(v []*float64) {
	for i := 1; i+1 < len(v); i++ {
		if v[i] == nil && v[i-1] != nil && v[i+1] != nil {
			v[i] = v[i-1]
		}
	}
}
