package alerts

import (
	"encoding/json"
	"errors"
	"time"

	"ncc/internal/proto"
	"ncc/internal/store"
)

const (
	offlineAfter = 3 * proto.Interval // as the status shown on screen
	// After the panel starts, servers look silent until their agents send.
	startGrace = 2 * time.Minute
)

// Engine checks every alert of every server.
type Engine struct {
	St       *store.Store
	Enqueue  func(text string) bool
	Ready    func() bool // whether Telegram is configured
	Started  time.Time
	Location *time.Location
}

// observe reads an item of a server. Offline servers give no reading for the
// other items, which stay as they were.
func observe(rule store.AlertRule, v store.Server, now time.Time) Observation {
	if v.LastSeen == nil {
		return Observation{}
	}
	silent := now.Sub(*v.LastSeen) >= offlineAfter
	if rule.Item == "offline" {
		after := max(time.Duration(rule.AfterS)*time.Second, offlineAfter)
		return Observation{Have: true, Above: now.Sub(*v.LastSeen) >= after, Since: *v.LastSeen,
			Value: now.Sub(*v.LastSeen).Seconds()}
	}
	if silent || v.Latest == nil {
		return Observation{}
	}
	if rule.Item == "services" {
		if v.Latest.FailedServices == nil {
			return Observation{}
		}
		list := *v.Latest.FailedServices
		return Observation{Have: true, Above: len(list) > 0, Services: list, Value: float64(len(list))}
	}
	value, ok := Percent(rule.Item, v.Latest)
	if !ok {
		return Observation{}
	}
	return Observation{Have: true, Value: value, Above: value >= rule.Threshold}
}

// Percent is the current value of a percentage item.
func Percent(item string, s *proto.Sample) (float64, bool) {
	share := func(used, total uint64) (float64, bool) {
		if total == 0 {
			return 0, false
		}
		return float64(used) / float64(total) * 100, true
	}
	switch {
	case s == nil:
	case item == "cpu" && s.CPUPercent != nil:
		return *s.CPUPercent, true
	case item == "mem" && s.Memory != nil:
		return share(s.Memory.Used, s.Memory.Total)
	case item == "swap" && s.Memory != nil:
		return share(s.Memory.SwapUsed, s.Memory.SwapTotal)
	case len(item) > len(diskPrefix) && item[:len(diskPrefix)] == diskPrefix:
		for _, d := range s.Disks {
			if diskPrefix+d.Mount == item {
				return share(d.Used, d.Total)
			}
		}
	}
	return 0, false
}

// Tick checks everything once. It runs every few seconds.
func (e *Engine) Tick(now time.Time) error {
	if !e.Ready() {
		return nil
	}
	servers, err := e.St.ListServers()
	if err != nil {
		return err
	}
	rules, err := e.St.AllAlertRules()
	if err != nil {
		return err
	}
	states, err := e.St.AllAlertStates()
	if err != nil {
		return err
	}
	var errs []error
	for _, v := range servers {
		for _, rule := range ItemsFor(v.Latest, rules[v.ID]) {
			saved := states[v.ID][rule.Item]
			if !rule.Enabled {
				if saved != "" {
					errs = append(errs, e.St.DeleteAlertState(v.ID, rule.Item))
				}
				continue
			}
			if (rule.Item == "offline" || rule.Item == "daily") && now.Sub(e.Started) < startGrace {
				continue
			}
			if rule.Item == "daily" {
				errs = append(errs, e.daily(v, rule, saved, now))
				continue
			}
			var st State
			if saved != "" {
				json.Unmarshal([]byte(saved), &st)
			}
			next, ev := Step(rule, st, observe(rule, v, now), now)
			data, err := json.Marshal(next)
			if err != nil {
				return err
			}
			switch {
			case next.Firing || !next.AboveSince.IsZero():
				if string(data) != saved {
					errs = append(errs, e.St.SaveAlertState(v.ID, rule.Item, string(data)))
				}
			case saved != "":
				errs = append(errs, e.St.DeleteAlertState(v.ID, rule.Item))
			}
			if ev != nil {
				e.Enqueue(Format(v.Name, rule, *ev, now, e.Location))
			}
		}
	}
	return errors.Join(errs...)
}

// daily sends the daily check once a day, at the chosen time or, if the
// panel was off then, as soon as it is back that same day.
func (e *Engine) daily(v store.Server, rule store.AlertRule, saved string, now time.Time) error {
	local := now.In(e.Location)
	day := local.Format(time.DateOnly)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, e.Location)
	if local.Before(midnight.Add(time.Duration(rule.AfterS) * time.Second)) {
		return nil
	}
	var st struct {
		LastDay string `json:"last_day"`
	}
	json.Unmarshal([]byte(saved), &st)
	if st.LastDay == day {
		return nil
	}
	data, _ := json.Marshal(map[string]string{"last_day": day})
	if err := e.St.SaveAlertState(v.ID, rule.Item, string(data)); err != nil {
		return err
	}
	e.Enqueue(DailyMessage(v, now, e.Location))
	return nil
}

// Firing tells, for each item of a server, since when it is alerting.
func Firing(states map[string]string) map[string]time.Time {
	out := map[string]time.Time{}
	for item, data := range states {
		var st State
		if json.Unmarshal([]byte(data), &st) == nil && st.Firing {
			out[item] = st.FiredAt
		}
	}
	return out
}
