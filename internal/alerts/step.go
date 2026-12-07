package alerts

import (
	"slices"
	"time"

	"ncc/internal/store"
)

// recoverAfter is how long a value stays below the limit before "back to
// normal", so that a value near the limit does not alternate messages.
const recoverAfter = time.Minute

type Kind int

const (
	Fire Kind = iota + 1
	Remind
	Recover
	More // a new failed service while already alerting
)

// State is what an alert remembers between readings. It is saved, so a
// restart of the panel neither repeats nor loses alerts.
type State struct {
	Firing     bool      `json:"firing,omitempty"`
	AboveSince time.Time `json:"above_since,omitzero"` // counting towards the alert
	FiredAt    time.Time `json:"fired_at,omitzero"`    // when the problem started
	LastSent   time.Time `json:"last_sent,omitzero"`
	BelowSince time.Time `json:"below_since,omitzero"` // counting towards recovery
	Known      []string  `json:"known,omitempty"`      // failed services already reported
}

// Observation is one reading of an item.
type Observation struct {
	Have     bool // false: no reading now, nothing changes
	Value    float64
	Above    bool
	Since    time.Time // when the problem started, if known (offline)
	Services []string
}

type Event struct {
	Kind     Kind
	Value    float64
	Since    time.Time
	Lasted   time.Duration
	Services []string
}

// Step advances the alert of one item by one reading.
func Step(rule store.AlertRule, st State, obs Observation, now time.Time) (State, *Event) {
	if !obs.Have {
		return st, nil
	}
	if !st.Firing {
		if !obs.Above {
			return State{}, nil
		}
		if st.AboveSince.IsZero() {
			st.AboveSince = now
			if !obs.Since.IsZero() {
				st.AboveSince = obs.Since
			}
		}
		if now.Sub(st.AboveSince) < time.Duration(rule.AfterS)*time.Second {
			return st, nil
		}
		st = State{Firing: true, FiredAt: st.AboveSince, LastSent: now, Known: obs.Services}
		return st, &Event{Kind: Fire, Value: obs.Value, Since: st.FiredAt, Services: obs.Services}
	}

	if obs.Above {
		st.BelowSince = time.Time{}
		var added []string
		for _, s := range obs.Services {
			if !slices.Contains(st.Known, s) {
				added = append(added, s)
			}
		}
		st.Known = obs.Services
		if len(added) > 0 {
			st.LastSent = now
			return st, &Event{Kind: More, Services: added, Since: st.FiredAt}
		}
		if rule.RemindS > 0 && now.Sub(st.LastSent) >= time.Duration(rule.RemindS)*time.Second {
			st.LastSent = now
			return st, &Event{Kind: Remind, Value: obs.Value, Since: st.FiredAt, Services: obs.Services}
		}
		return st, nil
	}

	wait := recoverAfter
	if rule.Item == "offline" {
		wait = 0 // data arrived: it is back
	}
	if st.BelowSince.IsZero() {
		st.BelowSince = now
	}
	if now.Sub(st.BelowSince) < wait {
		return st, nil
	}
	return State{}, &Event{Kind: Recover, Value: obs.Value, Lasted: now.Sub(st.FiredAt)}
}
