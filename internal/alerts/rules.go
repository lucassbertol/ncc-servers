// Package alerts decides when to warn about a server, and what to say.
package alerts

import (
	"errors"
	"slices"
	"strings"

	"ncc/internal/proto"
	"ncc/internal/store"
)

const diskPrefix = "disk:"

var defaults = map[string]store.AlertRule{
	"offline":  {Item: "offline", Enabled: true, AfterS: 60, RemindS: 600},
	"cpu":      {Item: "cpu", Enabled: true, Threshold: 90, AfterS: 300, RemindS: 600},
	"mem":      {Item: "mem", Enabled: true, Threshold: 90, AfterS: 300, RemindS: 600},
	"swap":     {Item: "swap", Enabled: false, Threshold: 50, AfterS: 300, RemindS: 600},
	"disk":     {Enabled: true, Threshold: 85, AfterS: 0, RemindS: 600},
	"services": {Item: "services", Enabled: true, AfterS: 0, RemindS: 600},
	// The daily check keeps its time of day, in seconds after midnight, in AfterS.
	"daily": {Item: "daily", Enabled: false, AfterS: 8 * 3600},
}

// Default is the rule of an item nobody configured.
func Default(item string) store.AlertRule {
	if mount, ok := strings.CutPrefix(item, diskPrefix); ok && mount != "" {
		r := defaults["disk"]
		r.Item = item
		return r
	}
	return defaults[item]
}

// HasThreshold says whether the item is a percentage.
func HasThreshold(item string) bool {
	return item != "offline" && item != "services" && item != "daily"
}

// Label names the item for people.
func Label(item string) string {
	if mount, ok := strings.CutPrefix(item, diskPrefix); ok {
		return "Disco " + mount
	}
	return map[string]string{"offline": "Fora do ar", "cpu": "CPU", "mem": "RAM", "swap": "Swap", "services": "Serviços com falha", "daily": "Verificação diária"}[item]
}

// ItemsFor lists the rules of a server: every item it has, with the stored
// setting or the default. Disks that disappeared keep their stored rule.
func ItemsFor(latest *proto.Sample, stored []store.AlertRule) []store.AlertRule {
	var disks []string
	if latest != nil {
		for _, d := range latest.Disks {
			disks = append(disks, diskPrefix+d.Mount)
		}
	}
	saved := map[string]store.AlertRule{}
	for _, r := range stored {
		saved[r.Item] = r
		if strings.HasPrefix(r.Item, diskPrefix) && !slices.Contains(disks, r.Item) {
			disks = append(disks, r.Item)
		}
	}
	slices.Sort(disks)
	items := append(append([]string{"offline", "cpu", "mem", "swap"}, disks...), "services", "daily")
	out := make([]store.AlertRule, len(items))
	for i, item := range items {
		if r, ok := saved[item]; ok {
			out[i] = r
		} else {
			out[i] = Default(item)
		}
	}
	return out
}

// Validate checks a rule sent by the screen.
func Validate(r store.AlertRule) error {
	if Default(r.Item).Item == "" || len(r.Item) > proto.MaxStringLen+len(diskPrefix) {
		return errors.New("item desconhecido: " + r.Item)
	}
	if HasThreshold(r.Item) && (r.Threshold < 1 || r.Threshold > 100) {
		return errors.New(Label(r.Item) + ": o limite deve ficar entre 1% e 100%")
	}
	if r.Item == "daily" {
		if r.AfterS < 0 || r.AfterS >= 86400 || r.AfterS%60 != 0 || r.RemindS != 0 {
			return errors.New("verificação diária: horário inválido")
		}
		return nil
	}
	least := 0
	if r.Item == "offline" {
		least = 30
	}
	if r.AfterS < least || r.AfterS > 3600 {
		return errors.New(Label(r.Item) + ": tempo até avisar fora do permitido")
	}
	if r.RemindS != 0 && (r.RemindS < 300 || r.RemindS > 86400) {
		return errors.New(Label(r.Item) + ": o lembrete deve ser de 5 min a 24 h, ou nunca")
	}
	return nil
}
