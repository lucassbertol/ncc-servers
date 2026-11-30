package store

import (
	"errors"
	"testing"
	"time"

	"ncc/internal/proto"
)

func cpuSample(cpu float64) proto.Sample { return proto.Sample{CPUPercent: &cpu} }

func add(t *testing.T, s *Store, id int64, at time.Time, sample proto.Sample) {
	t.Helper()
	if err := s.AddSample(id, at, sample); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, s *Store, table string) (n int) {
	t.Helper()
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func history(t *testing.T, s *Store, id int64, rng string, now time.Time) Series {
	t.Helper()
	h, err := s.History(id, rng, now)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// at returns the value of a series at a moment.
func at(t *testing.T, h Series, values []*float64, when time.Time) *float64 {
	t.Helper()
	for i, ts := range h.T {
		if ts == when.Unix() {
			return values[i]
		}
	}
	t.Fatalf("%v not in the grid", when)
	return nil
}

func want(t *testing.T, got *float64, expected float64) {
	t.Helper()
	if got == nil || *got != expected {
		t.Errorf("got %v, want %v", deref(got), expected)
	}
}

func deref(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestAddSampleUpdatesServer(t *testing.T) {
	s := openTemp(t)
	server, _ := mustCreate(t, s, "web")
	add(t, s, server.ID, t0, proto.Sample{}) // empty still counts as a sign of life
	got, _ := s.GetServer(server.ID)
	if got.LastSeen == nil || !got.LastSeen.Equal(t0) || got.Latest == nil {
		t.Fatalf("%+v", got)
	}
	add(t, s, server.ID, t0.Add(time.Second), cpuSample(5))
	got, _ = s.GetServer(server.ID)
	want(t, got.Latest.CPUPercent, 5)
	if err := s.AddSample(99, t0, proto.Sample{}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestHistoryValues(t *testing.T) {
	s := openTemp(t)
	server, _ := mustCreate(t, s, "web")
	add(t, s, server.ID, t0, proto.Sample{
		Memory: &proto.Memory{Used: 1, Total: 4},
		Disks:  []proto.Disk{{Mount: "/", Used: 9, Total: 10}, {Mount: "/empty"}},
		Net:    &proto.Net{RxBps: 100, TxBps: 50},
	})
	h := history(t, s, server.ID, "1h", t0)
	if len(h.T) != 360 || h.T[359] != t0.Unix() || h.T[1]-h.T[0] != 10 {
		t.Fatalf("grid: %d points", len(h.T))
	}
	want(t, at(t, h, h.Mem, t0), 25)
	want(t, at(t, h, h.Rx, t0), 100)
	want(t, at(t, h, h.Tx, t0), 50)
	want(t, at(t, h, h.Disks["/"], t0), 90)
	if v := at(t, h, h.Swap, t0); v != nil {
		t.Errorf("swap without swap = %v", *v)
	}
	if v := at(t, h, h.CPU, t0); v != nil {
		t.Errorf("cpu not collected = %v", *v)
	}
	if _, ok := h.Disks["/empty"]; ok {
		t.Error("disk without size must not be charted")
	}
}

func TestHistorySteps(t *testing.T) {
	s := openTemp(t)
	server, _ := mustCreate(t, s, "web")
	for rng, c := range map[string]struct{ points, step int }{
		"1h": {360, 10}, "6h": {360, 60}, "24h": {288, 300}, "7d": {672, 900}, "30d": {720, 3600},
	} {
		h := history(t, s, server.ID, rng, t0.Add(7*time.Second))
		if len(h.T) != c.points || int(h.T[1]-h.T[0]) != c.step || len(h.CPU) != c.points || h.Disks == nil {
			t.Errorf("%s: %d points", rng, len(h.T))
		}
		if h.T[len(h.T)-1]%int64(c.step) != 0 {
			t.Errorf("%s: grid not aligned", rng)
		}
	}
	if _, err := s.History(server.ID, "2d", t0); !errors.Is(err, ErrBadRange) {
		t.Error(err)
	}
	if _, err := s.History(99, "1h", t0); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
}

func TestHistoryGap(t *testing.T) {
	s := openTemp(t)
	server, _ := mustCreate(t, s, "web")
	for sec := 0; sec <= 900; sec += 10 {
		if sec <= 300 || sec >= 600 {
			add(t, s, server.ID, t0.Add(time.Duration(sec)*time.Second), cpuSample(50))
		}
	}
	h := history(t, s, server.ID, "1h", t0.Add(900*time.Second))
	for sec := 310; sec < 600; sec += 10 {
		if v := at(t, h, h.CPU, t0.Add(time.Duration(sec)*time.Second)); v != nil {
			t.Fatalf("second %d should be empty", sec)
		}
	}
	want(t, at(t, h, h.CPU, t0.Add(300*time.Second)), 50)
	want(t, at(t, h, h.CPU, t0.Add(600*time.Second)), 50)
}

func TestHistoryIgnoresArrivalJitter(t *testing.T) {
	s := openTemp(t)
	server, _ := mustCreate(t, s, "web")
	for _, sec := range []int{0, 19, 20} { // nothing fell in the 10..19 bucket start
		add(t, s, server.ID, t0.Add(time.Duration(sec)*time.Second), cpuSample(float64(sec)))
	}
	add(t, s, server.ID, t0.Add(41*time.Second), cpuSample(41)) // 30..39 empty
	h := history(t, s, server.ID, "1h", t0.Add(50*time.Second))
	want(t, at(t, h, h.CPU, t0.Add(30*time.Second)), 20)
	if v := at(t, h, h.CPU, t0.Add(50*time.Second)); v != nil {
		t.Error("the newest empty point stays empty")
	}
}

func TestRollupAverageAndMax(t *testing.T) {
	s := openTemp(t)
	server, _ := mustCreate(t, s, "web")
	for i, v := range []float64{10, 20, 60} {
		sample := cpuSample(v)
		sample.Disks = []proto.Disk{{Mount: "/", Used: uint64(v), Total: 100}}
		add(t, s, server.ID, t0.Add(time.Duration(i)*10*time.Second), sample)
	}
	add(t, s, server.ID, t0.Add(5*time.Minute), cpuSample(99)) // block still open
	if err := s.Maintain(t0.Add(6 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	var avg, max, diskAvg, diskMax float64
	if err := s.db.QueryRow(`SELECT cpu, cpu_max FROM samples_5m`).Scan(&avg, &max); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(`SELECT used, used_max FROM disks_5m`).Scan(&diskAvg, &diskMax); err != nil {
		t.Fatal(err)
	}
	if avg != 30 || max != 60 || diskAvg != 30 || diskMax != 60 || count(t, s, "samples_5m") != 1 {
		t.Fatalf("avg %v max %v disk %v %v", avg, max, diskAvg, diskMax)
	}
	h := history(t, s, server.ID, "7d", t0.Add(6*time.Minute))
	want(t, at(t, h, h.CPU, t0), 30)
	want(t, at(t, h, h.Disks["/"], t0), 30)
}

func TestMaintainAfterDowntime(t *testing.T) {
	s := openTemp(t)
	server, _ := mustCreate(t, s, "web")
	old := t0.Add(-30 * time.Hour)
	add(t, s, server.ID, old, proto.Sample{CPUPercent: new(float64), Disks: []proto.Disk{{Mount: "/", Total: 1}}})
	if err := s.Maintain(t0); err != nil {
		t.Fatal(err)
	}
	if count(t, s, "samples_raw") != 0 || count(t, s, "disks_raw") != 0 ||
		count(t, s, "samples_5m") != 1 || count(t, s, "disks_5m") != 1 {
		t.Fatal("old samples must be summarized and then deleted")
	}
}

func TestMaintainCatchesUpAfterEarlierRollups(t *testing.T) {
	s := openTemp(t)
	server, _ := mustCreate(t, s, "web")
	add(t, s, server.ID, t0, cpuSample(1))
	s.Maintain(t0.Add(10 * time.Minute))
	add(t, s, server.ID, t0.Add(20*time.Minute), cpuSample(2))
	if err := s.Maintain(t0.Add(48 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "samples_5m"); n != 2 {
		t.Fatalf("summaries = %d", n)
	}
}

func TestMaintainIdempotent(t *testing.T) {
	s := openTemp(t)
	server, _ := mustCreate(t, s, "web")
	add(t, s, server.ID, t0, cpuSample(10))
	add(t, s, server.ID, t0.Add(4*time.Minute), cpuSample(50))
	s.Maintain(t0.Add(10 * time.Minute))
	// The first raw sample expires; the summary must not be recomputed.
	for range 2 {
		if err := s.Maintain(t0.Add(24*time.Hour + time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	var avg float64
	s.db.QueryRow(`SELECT cpu FROM samples_5m`).Scan(&avg)
	if avg != 30 || count(t, s, "samples_5m") != 1 || count(t, s, "samples_raw") != 1 {
		t.Fatalf("avg %v", avg)
	}
}

func TestSummariesExpire(t *testing.T) {
	s := openTemp(t)
	server, _ := mustCreate(t, s, "web")
	add(t, s, server.ID, t0, proto.Sample{Disks: []proto.Disk{{Mount: "/", Total: 1}}})
	s.Maintain(t0.Add(time.Hour))
	s.Maintain(t0.Add(31 * 24 * time.Hour))
	if count(t, s, "samples_5m") != 0 || count(t, s, "disks_5m") != 0 {
		t.Fatal("31 day old summaries must be deleted")
	}
}

func TestDeleteServerDeletesHistory(t *testing.T) {
	s := openTemp(t)
	server, _ := mustCreate(t, s, "web")
	add(t, s, server.ID, t0, proto.Sample{Disks: []proto.Disk{{Mount: "/", Total: 1}}})
	s.Maintain(t0.Add(time.Hour))
	if err := s.DeleteServer(server.ID); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"samples_raw", "disks_raw", "samples_5m", "disks_5m"} {
		if n := count(t, s, table); n != 0 {
			t.Errorf("%s still has %d rows", table, n)
		}
	}
}

func TestRecentCPU(t *testing.T) {
	s := openTemp(t)
	a, _ := mustCreate(t, s, "a")
	b, _ := mustCreate(t, s, "b")
	silent, _ := mustCreate(t, s, "silent")
	now := t0.Add(30 * time.Second) // t0 starts a minute
	add(t, s, a.ID, t0, cpuSample(10))
	add(t, s, a.ID, t0.Add(20*time.Second), cpuSample(30))
	add(t, s, a.ID, t0.Add(-59*time.Minute), cpuSample(5))
	add(t, s, a.ID, t0.Add(-60*time.Minute), cpuSample(99))
	add(t, s, b.ID, t0.Add(-time.Minute), cpuSample(70))
	got, err := s.RecentCPU(now)
	if err != nil {
		t.Fatal(err)
	}
	va, vb := got[a.ID], got[b.ID]
	if len(va) != RecentPoints || len(vb) != RecentPoints {
		t.Fatalf("lengths %d %d", len(va), len(vb))
	}
	want(t, va[59], 20)
	want(t, va[0], 5)
	want(t, vb[58], 70)
	if va[58] != nil || vb[59] != nil {
		t.Error("minutes without samples must be empty and servers separate")
	}
	for _, v := range va {
		if v != nil && *v == 99 {
			t.Error("sample older than one hour included")
		}
	}
	if _, ok := got[silent.ID]; ok {
		t.Error("server without samples must be absent")
	}
}
