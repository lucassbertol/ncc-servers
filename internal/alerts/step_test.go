package alerts

import (
	"reflect"
	"testing"
	"time"

	"ncc/internal/store"
)

var t0 = time.Date(2026, 12, 7, 14, 0, 0, 0, time.UTC)

func at(min, sec int) time.Time {
	return t0.Add(time.Duration(min)*time.Minute + time.Duration(sec)*time.Second)
}

var cpu = store.AlertRule{Item: "cpu", Enabled: true, Threshold: 90, AfterS: 300, RemindS: 600}

// run feeds one reading per 10 s and returns the events, keyed by second.
func run(t *testing.T, rule store.AlertRule, values func(sec int) float64, seconds int) (State, map[int]Event) {
	t.Helper()
	var st State
	events := map[int]Event{}
	for sec := 0; sec <= seconds; sec += 10 {
		v := values(sec)
		var ev *Event
		st, ev = Step(rule, st, Observation{Have: true, Value: v, Above: v >= rule.Threshold}, at(0, sec))
		if ev != nil {
			events[sec] = *ev
		}
	}
	return st, events
}

// The example of the design: 90% for 5 minutes alerts; every 10 minutes after
// that, again; 1 minute below, back to normal.
func TestStepFireRemindRecover(t *testing.T) {
	high := func(sec int) float64 {
		if sec < 31*60 {
			return 95
		}
		return 40
	}
	st, ev := run(t, cpu, high, 40*60)
	want := map[int]Kind{300: Fire, 900: Remind, 1500: Remind, 31*60 + 60: Recover}
	if len(ev) != len(want) {
		t.Fatalf("events %v", ev)
	}
	for sec, kind := range want {
		if ev[sec].Kind != kind {
			t.Errorf("second %d: %v, want %v", sec, ev[sec].Kind, kind)
		}
	}
	if !ev[300].Since.Equal(t0) || ev[300].Value != 95 || !ev[900].Since.Equal(t0) {
		t.Errorf("fire %+v remind %+v", ev[300], ev[900])
	}
	if !reflect.DeepEqual(st, State{}) {
		t.Errorf("state after recovery: %+v", st)
	}
}

func TestStepReadingBelowResetsTheCount(t *testing.T) {
	dip := func(sec int) float64 {
		if sec == 240 {
			return 50
		}
		return 95
	}
	_, ev := run(t, cpu, dip, 560)
	if len(ev) != 1 || ev[250+300].Kind != Fire { // counted again from 250 s
		t.Fatalf("events %v", ev)
	}
}

func TestStepShortDipDoesNotRecover(t *testing.T) {
	values := func(sec int) float64 {
		if sec >= 400 && sec < 440 { // 40 s below
			return 50
		}
		return 95
	}
	_, ev := run(t, cpu, values, 800)
	for sec, e := range ev {
		if e.Kind == Recover {
			t.Fatalf("recovered at %d after a short dip", sec)
		}
	}
}

func TestStepImmediateAndNeverRemind(t *testing.T) {
	disk := store.AlertRule{Item: "disk:/", Enabled: true, Threshold: 85, AfterS: 0, RemindS: 0}
	_, ev := run(t, disk, func(int) float64 { return 90 }, 3600)
	if len(ev) != 1 || ev[0].Kind != Fire {
		t.Fatalf("events %v", ev)
	}
}

func TestStepWithoutReading(t *testing.T) {
	st := State{Firing: true, FiredAt: t0, LastSent: t0}
	got, ev := Step(cpu, st, Observation{}, at(30, 0))
	if ev != nil || got.LastSent != st.LastSent || got.Firing != st.Firing || got.FiredAt != st.FiredAt {
		t.Fatal("no reading changes nothing", got, ev)
	}
}

func TestStepServices(t *testing.T) {
	rule := store.AlertRule{Item: "services", Enabled: true, RemindS: 600}
	obs := func(names ...string) Observation {
		return Observation{Have: true, Above: len(names) > 0, Services: names}
	}
	st, ev := Step(rule, State{}, obs("nginx.service"), t0)
	if ev == nil || ev.Kind != Fire || ev.Services[0] != "nginx.service" {
		t.Fatal(ev)
	}
	st, ev = Step(rule, st, obs("nginx.service"), at(1, 0))
	if ev != nil {
		t.Fatal("same list: no message", ev)
	}
	st, ev = Step(rule, st, obs("nginx.service", "cron.service"), at(2, 0))
	if ev == nil || ev.Kind != More || len(ev.Services) != 1 || ev.Services[0] != "cron.service" {
		t.Fatal(ev)
	}
	st, ev = Step(rule, st, obs("cron.service"), at(3, 0)) // one recovered: no message
	if ev != nil {
		t.Fatal(ev)
	}
	st, ev = Step(rule, st, obs("cron.service"), at(12, 0))
	if ev == nil || ev.Kind != Remind {
		t.Fatal("remind 10 min after the last message", ev)
	}
	st, _ = Step(rule, st, obs(), at(13, 0))
	if _, ev = Step(rule, st, obs(), at(14, 0)); ev == nil || ev.Kind != Recover {
		t.Fatal(ev)
	}
}

func TestStepOfflineRecoversAtOnce(t *testing.T) {
	rule := store.AlertRule{Item: "offline", Enabled: true, AfterS: 60, RemindS: 600}
	seen := t0
	st, ev := Step(rule, State{}, Observation{Have: true, Above: true, Since: seen}, at(1, 0))
	if ev == nil || ev.Kind != Fire || !ev.Since.Equal(seen) {
		t.Fatal(ev)
	}
	_, ev = Step(rule, st, Observation{Have: true, Above: false}, at(13, 0))
	if ev == nil || ev.Kind != Recover || ev.Lasted != 13*time.Minute {
		t.Fatal(ev)
	}
}
