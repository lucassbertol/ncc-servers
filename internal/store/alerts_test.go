package store

import (
	"reflect"
	"testing"
)

func TestAlertRulesAndStates(t *testing.T) {
	s := openTemp(t)
	a, _ := mustCreate(t, s, "a")
	b, _ := mustCreate(t, s, "b")
	if rules, err := s.AlertRules(a.ID); err != nil || len(rules) != 0 {
		t.Fatal(rules, err)
	}
	want := []AlertRule{
		{Item: "cpu", Enabled: true, Threshold: 90, AfterS: 300, RemindS: 600},
		{Item: "disk:/dados", Enabled: false, Threshold: 85, AfterS: 0, RemindS: 0},
	}
	if err := s.SetAlertRules(a.ID, want); err != nil {
		t.Fatal(err)
	}
	s.SetAlertRules(a.ID, want[:1]) // replacing one keeps the other
	s.SetAlertRules(b.ID, []AlertRule{{Item: "mem", Enabled: true, Threshold: 70}})
	got, _ := s.AlertRules(a.ID)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	all, _ := s.AllAlertRules()
	if len(all[a.ID]) != 2 || len(all[b.ID]) != 1 {
		t.Fatal(all)
	}
	if err := s.SetAlertRules(99, want); err == nil {
		t.Error("rules for a missing server accepted")
	}

	s.SaveAlertState(a.ID, "cpu", `{"firing":true}`)
	s.SaveAlertState(a.ID, "cpu", `{"firing":false}`)
	states, _ := s.AllAlertStates()
	if states[a.ID]["cpu"] != `{"firing":false}` {
		t.Fatal(states)
	}
	s.DeleteAlertState(a.ID, "cpu")
	if one, _ := s.AlertStates(a.ID); len(one) != 0 {
		t.Fatal(one)
	}

	s.SaveAlertState(a.ID, "mem", "{}")
	s.DeleteServer(a.ID)
	if n := count(t, s, "alert_rules"); n != 1 {
		t.Errorf("rules left: %d", n)
	}
	if n := count(t, s, "alert_state"); n != 0 {
		t.Errorf("states left: %d", n)
	}
}
