package alerts

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ncc/internal/proto"
	"ncc/internal/store"
)

type harness struct {
	t    *testing.T
	st   *store.Store
	eng  *Engine
	sent []string
}

func newHarness(t *testing.T, path string, started time.Time) *harness {
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	h := &harness{t: t, st: st}
	h.eng = &Engine{St: st, Started: started, Location: time.UTC,
		Ready:   func() bool { return true },
		Enqueue: func(text string) bool { h.sent = append(h.sent, text); return true }}
	return h
}

func (h *harness) tick(now time.Time) {
	h.t.Helper()
	if err := h.eng.Tick(now); err != nil {
		h.t.Fatal(err)
	}
}

func sample(cpu float64) proto.Sample {
	return proto.Sample{CPUPercent: &cpu, Memory: &proto.Memory{Used: 1, Total: 10},
		Disks: []proto.Disk{{Mount: "/", Used: 1, Total: 10}}}
}

func TestEngineSendsOnceAndRemembersAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "panel.db")
	h := newHarness(t, path, t0.Add(-time.Hour))
	fog, _, _ := h.st.CreateServer("FOG", t0)
	for sec := 0; sec <= 330; sec += 10 {
		h.st.AddSample(fog.ID, at(0, sec), sample(97))
		h.tick(at(0, sec))
	}
	if len(h.sent) != 1 || h.sent[0] != "🔴 FOG: CPU em 97% (limite 90%) há 5 min" {
		t.Fatalf("sent %q", h.sent)
	}
	// A new engine on the same database (the panel restarted) repeats nothing.
	again := newHarness(t, path, at(5, 40))
	again.st.AddSample(fog.ID, at(5, 40), sample(97))
	again.tick(at(5, 40))
	if len(again.sent) != 0 {
		t.Fatalf("repeated after restart: %q", again.sent)
	}
}

func TestEngineOffline(t *testing.T) {
	h := newHarness(t, filepath.Join(t.TempDir(), "panel.db"), t0.Add(-time.Hour))
	fog, _, _ := h.st.CreateServer("FOG", t0)
	h.st.CreateServer("novo", t0) // never sent: no alert
	h.st.AddSample(fog.ID, t0, sample(97))
	h.tick(at(0, 50))
	if len(h.sent) != 0 {
		t.Fatal(h.sent)
	}
	h.tick(at(1, 0))
	if len(h.sent) != 1 || h.sent[0] != "🔴 FOG está fora do ar desde 14:00" {
		t.Fatalf("sent %q", h.sent)
	}
	// Offline, the CPU of its last sample is not alerted nor reminded.
	h.tick(at(9, 0))
	h.tick(at(11, 0))
	if len(h.sent) != 2 || !strings.HasPrefix(h.sent[1], "⏰ FOG continua fora do ar") {
		t.Fatalf("sent %q", h.sent)
	}
	h.st.AddSample(fog.ID, at(12, 0), sample(10))
	h.tick(at(12, 0))
	if len(h.sent) != 3 || h.sent[2] != "🟢 FOG voltou a enviar dados (fora do ar por 12 min)" {
		t.Fatalf("sent %q", h.sent)
	}
}

// After a restart of the panel every server looks silent for a moment.
func TestEngineGraceAfterStart(t *testing.T) {
	h := newHarness(t, filepath.Join(t.TempDir(), "panel.db"), t0)
	fog, _, _ := h.st.CreateServer("FOG", t0)
	h.st.AddSample(fog.ID, t0.Add(-time.Hour), sample(10))
	h.tick(at(1, 50))
	if len(h.sent) != 0 {
		t.Fatal(h.sent)
	}
	h.tick(at(2, 0))
	if len(h.sent) != 1 {
		t.Fatal(h.sent)
	}
}

func TestEngineRulesAndReadiness(t *testing.T) {
	h := newHarness(t, filepath.Join(t.TempDir(), "panel.db"), t0.Add(-time.Hour))
	fog, _, _ := h.st.CreateServer("FOG", t0)
	h.st.SetAlertRules(fog.ID, []store.AlertRule{{Item: "cpu", Enabled: false, Threshold: 90, AfterS: 0}})
	h.st.AddSample(fog.ID, t0, sample(99))
	h.tick(t0)
	if len(h.sent) != 0 {
		t.Fatal("disabled item alerted:", h.sent)
	}
	h.eng.Ready = func() bool { return false }
	h.st.SetAlertRules(fog.ID, []store.AlertRule{{Item: "cpu", Enabled: true, Threshold: 90, AfterS: 0}})
	h.tick(at(0, 10))
	if len(h.sent) != 0 {
		t.Fatal("sent without Telegram:", h.sent)
	}
	h.eng.Ready = func() bool { return true }
	h.tick(at(0, 20))
	if len(h.sent) != 1 {
		t.Fatal(h.sent)
	}
	// Turning off an alerting item ends it quietly.
	h.st.SetAlertRules(fog.ID, []store.AlertRule{{Item: "cpu", Enabled: false, Threshold: 90}})
	h.tick(at(0, 30))
	if states, _ := h.st.AlertStates(fog.ID); states["cpu"] != "" || len(h.sent) != 1 {
		t.Fatal(states, h.sent)
	}
}

func TestItemsFor(t *testing.T) {
	latest := &proto.Sample{Disks: []proto.Disk{{Mount: "/dados"}, {Mount: "/"}}}
	stored := []store.AlertRule{{Item: "disk:/antigo", Threshold: 70}, {Item: "cpu", Enabled: false, Threshold: 80, AfterS: 60, RemindS: 0}}
	var items []string
	for _, r := range ItemsFor(latest, stored) {
		items = append(items, r.Item)
	}
	if strings.Join(items, " ") != "offline cpu mem swap disk:/ disk:/antigo disk:/dados services daily" {
		t.Fatal(items)
	}
	rules := ItemsFor(nil, stored)
	if rules[1].Enabled || rules[1].Threshold != 80 || rules[3].Enabled || !rules[0].Enabled || rules[0].RemindS != 600 {
		t.Fatalf("%+v", rules)
	}
}

func TestValidate(t *testing.T) {
	ok := []store.AlertRule{
		{Item: "cpu", Threshold: 90, AfterS: 300, RemindS: 600},
		{Item: "disk:/", Threshold: 1, AfterS: 0, RemindS: 0},
		{Item: "offline", AfterS: 30, RemindS: 86400},
		{Item: "services", AfterS: 0, RemindS: 300},
	}
	for _, r := range ok {
		if err := Validate(r); err != nil {
			t.Errorf("%+v: %v", r, err)
		}
	}
	bad := []store.AlertRule{
		{Item: "cpu", Threshold: 0}, {Item: "cpu", Threshold: 101}, {Item: "cpu", Threshold: 90, AfterS: -1},
		{Item: "cpu", Threshold: 90, AfterS: 3601}, {Item: "cpu", Threshold: 90, RemindS: 299},
		{Item: "cpu", Threshold: 90, RemindS: 86401}, {Item: "offline", AfterS: 10}, {Item: "rede", Threshold: 90},
		{Item: "disk:", Threshold: 90},
	}
	for _, r := range bad {
		if Validate(r) == nil {
			t.Errorf("%+v accepted", r)
		}
	}
}

func TestMessages(t *testing.T) {
	disk := store.AlertRule{Item: "disk:/dados", Threshold: 85}
	cases := map[string]string{
		Format("FOG", cpu, Event{Kind: Remind, Value: 95, Since: t0}, at(15, 0), time.UTC):                                              "⏰ FOG: CPU continua em 95% (limite 90%) desde 14:00",
		Format("FOG", cpu, Event{Kind: Recover, Value: 42}, at(40, 0), time.UTC):                                                        "🟢 FOG: CPU voltou ao normal (42%)",
		Format("FOG", disk, Event{Kind: Fire, Value: 91, Since: at(40, 0)}, at(40, 0), time.UTC):                                        "🔴 FOG: Disco /dados em 91% (limite 85%)",
		Format("FOG", store.AlertRule{Item: "services"}, Event{Kind: Fire, Services: []string{"a.service", "b.service"}}, t0, time.UTC): "⚠️ FOG: serviços com falha: a.service, b.service",
		Format("FOG", store.AlertRule{Item: "services"}, Event{Kind: More, Services: []string{"c.service"}}, t0, time.UTC):              "⚠️ FOG: novo serviço com falha: c.service",
		Format("FOG", store.AlertRule{Item: "services"}, Event{Kind: Recover}, t0, time.UTC):                                            "🟢 FOG: nenhum serviço com falha",
		Format("FOG", store.AlertRule{Item: "offline"}, Event{Kind: Fire, Since: t0.Add(-25 * time.Hour)}, t0, time.UTC):                "🔴 FOG está fora do ar desde 06/12 13:00",
	}
	for got, want := range cases {
		if got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
}

func TestTestMessage(t *testing.T) {
	seen := t0
	v := sample(42)
	v.FailedServices = &[]string{}
	fog := store.Server{Name: "FOG", LastSeen: &seen, Latest: &v}
	for rule, want := range map[store.AlertRule]string{
		{Item: "cpu", Enabled: true, Threshold: 90}:  "🧪 Teste · FOG: CPU agora em 42% (limite 90%, aviso ligado)",
		{Item: "mem", Enabled: false, Threshold: 90}: "🧪 Teste · FOG: RAM agora em 10% (limite 90%, aviso desligado)",
		{Item: "swap", Enabled: true, Threshold: 50}: "🧪 Teste · FOG: Swap sem leitura agora (limite 50%, aviso ligado)",
		{Item: "offline", Enabled: true, AfterS: 60}: "🧪 Teste · FOG: online, último dado há 5 s (aviso ligado)",
		{Item: "services", Enabled: true}:            "🧪 Teste · FOG: nenhum serviço com falha (aviso ligado)",
	} {
		if got := TestMessage(fog, rule, t0.Add(5*time.Second), time.UTC); got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}
}

func dailyRule(hour, minute int) store.AlertRule {
	return store.AlertRule{Item: "daily", Enabled: true, AfterS: hour*3600 + minute*60}
}

func TestDailyCheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "panel.db")
	h := newHarness(t, path, t0.Add(-time.Hour))
	fog, _, _ := h.st.CreateServer("FOG", t0)
	// Only the daily check, so that "offline" does not mix in.
	h.st.SetAlertRules(fog.ID, []store.AlertRule{dailyRule(14, 30), {Item: "offline", Enabled: false, AfterS: 60}})
	h.st.AddSample(fog.ID, at(29, 0), sample(10))
	h.tick(at(29, 50))
	if len(h.sent) != 0 {
		t.Fatal("before the time:", h.sent)
	}
	h.st.AddSample(fog.ID, at(30, 0), sample(10))
	h.tick(at(30, 4))
	h.tick(at(30, 14))
	if len(h.sent) != 1 || h.sent[0] != "✅ Verificação diária · FOG está online (último dado há 4 s)" {
		t.Fatalf("sent %q", h.sent)
	}
	// Restarted the same day: nothing again.
	again := newHarness(t, path, at(40, 0).Add(-time.Hour))
	again.tick(at(40, 0))
	if len(again.sent) != 0 {
		t.Fatal("repeated the same day:", again.sent)
	}
	// Next day, offline: says so.
	next := at(30, 0).Add(24 * time.Hour)
	again.tick(next)
	if len(again.sent) != 1 || again.sent[0] != "🔴 Verificação diária · FOG está fora do ar desde 07/12 14:30" {
		t.Fatalf("sent %q", again.sent)
	}
}

// The panel was off at the time: it sends when it comes back, that same day,
// after the grace period.
func TestDailyCheckLate(t *testing.T) {
	start := at(0, 0).Add(3 * time.Hour) // 17:00
	h := newHarness(t, filepath.Join(t.TempDir(), "panel.db"), start)
	fog, _, _ := h.st.CreateServer("FOG", t0)
	novo, _, _ := h.st.CreateServer("novo", t0)
	h.st.SetAlertRules(fog.ID, []store.AlertRule{dailyRule(8, 0)})
	h.st.SetAlertRules(novo.ID, []store.AlertRule{dailyRule(8, 0)})
	h.st.AddSample(fog.ID, start.Add(10*time.Second), sample(10))
	h.tick(start.Add(time.Minute))
	if len(h.sent) != 0 {
		t.Fatal("inside the grace period:", h.sent)
	}
	h.st.AddSample(fog.ID, start.Add(2*time.Minute), sample(10))
	h.tick(start.Add(2 * time.Minute))
	if len(h.sent) != 2 || h.sent[1] != "⚪ Verificação diária · novo ainda não enviou dados" {
		t.Fatalf("sent %q", h.sent)
	}
}

func TestDailyCheckOffByDefault(t *testing.T) {
	h := newHarness(t, filepath.Join(t.TempDir(), "panel.db"), t0.Add(-time.Hour))
	fog, _, _ := h.st.CreateServer("FOG", t0)
	h.st.AddSample(fog.ID, at(0, 0), sample(10))
	h.tick(at(23, 0).Add(9 * time.Hour))
	for _, m := range h.sent {
		if strings.Contains(m, "Verificação diária") {
			t.Fatal("sent while off:", m)
		}
	}
	if r := Default("daily"); r.Enabled || r.AfterS != 8*3600 {
		t.Fatalf("%+v", r)
	}
}

func TestDailyValidateAndTest(t *testing.T) {
	for _, r := range []store.AlertRule{{Item: "daily", AfterS: 0}, {Item: "daily", AfterS: 23*3600 + 59*60}} {
		if err := Validate(r); err != nil {
			t.Error(r, err)
		}
	}
	for _, r := range []store.AlertRule{{Item: "daily", AfterS: 86400}, {Item: "daily", AfterS: 30}, {Item: "daily", AfterS: -60}, {Item: "daily", AfterS: 60, RemindS: 600}} {
		if Validate(r) == nil {
			t.Errorf("%+v accepted", r)
		}
	}
	seen := t0
	v := sample(10)
	got := TestMessage(store.Server{Name: "FOG", LastSeen: &seen, Latest: &v}, dailyRule(8, 5), t0.Add(4*time.Second), time.UTC)
	if got != "🧪 Teste · Verificação diária · FOG está online (último dado há 4 s) · todo dia às 08:05, aviso ligado" {
		t.Fatal(got)
	}
}
