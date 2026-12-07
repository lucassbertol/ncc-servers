package alerts

import (
	"fmt"
	"strings"
	"time"

	"ncc/internal/store"
)

func percent(v float64) string { return fmt.Sprintf("%.0f%%", v) }

func clock(t, now time.Time, loc *time.Location) string {
	t, now = t.In(loc), now.In(loc)
	if t.YearDay() == now.YearDay() && t.Year() == now.Year() {
		return t.Format("15:04")
	}
	return t.Format("02/01 15:04")
}

func duration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 24*time.Hour:
		h, m := int(d.Hours()), int(d.Minutes())%60
		if m == 0 {
			return fmt.Sprintf("%d h", h)
		}
		return fmt.Sprintf("%d h %d min", h, m)
	default:
		return fmt.Sprintf("%d d %d h", int(d.Hours())/24, int(d.Hours())%24)
	}
}

func services(names []string) string {
	if len(names) == 1 {
		return "serviço com falha: " + names[0]
	}
	return "serviços com falha: " + strings.Join(names, ", ")
}

// Format is the Telegram message of an event.
func Format(server string, rule store.AlertRule, ev Event, now time.Time, loc *time.Location) string {
	since := clock(ev.Since, now, loc)
	switch rule.Item {
	case "offline":
		switch ev.Kind {
		case Fire:
			return fmt.Sprintf("🔴 %s está fora do ar desde %s", server, since)
		case Remind:
			return fmt.Sprintf("⏰ %s continua fora do ar desde %s", server, since)
		default:
			return fmt.Sprintf("🟢 %s voltou a enviar dados (fora do ar por %s)", server, duration(ev.Lasted))
		}
	case "services":
		switch ev.Kind {
		case Fire:
			return fmt.Sprintf("⚠️ %s: %s", server, services(ev.Services))
		case More:
			return fmt.Sprintf("⚠️ %s: novo %s", server, services(ev.Services))
		case Remind:
			return fmt.Sprintf("⏰ %s: continua com %s", server, services(ev.Services))
		default:
			return fmt.Sprintf("🟢 %s: nenhum serviço com falha", server)
		}
	}
	label, limit := Label(rule.Item), percent(rule.Threshold)
	switch ev.Kind {
	case Fire:
		text := fmt.Sprintf("🔴 %s: %s em %s (limite %s)", server, label, percent(ev.Value), limit)
		if rule.AfterS > 0 {
			text += " há " + duration(now.Sub(ev.Since))
		}
		return text
	case Remind:
		return fmt.Sprintf("⏰ %s: %s continua em %s (limite %s) desde %s", server, label, percent(ev.Value), limit, since)
	default:
		return fmt.Sprintf("🟢 %s: %s voltou ao normal (%s)", server, label, percent(ev.Value))
	}
}

// DailyMessage says whether the server is online.
func DailyMessage(v store.Server, now time.Time, loc *time.Location) string {
	return dailyMark(v, now) + " Verificação diária · " + dailyText(v, now, loc)
}

func dailyMark(v store.Server, now time.Time) string {
	switch {
	case v.LastSeen == nil:
		return "⚪"
	case now.Sub(*v.LastSeen) >= offlineAfter:
		return "🔴"
	}
	return "✅"
}

func dailyText(v store.Server, now time.Time, loc *time.Location) string {
	switch {
	case v.LastSeen == nil:
		return v.Name + " ainda não enviou dados"
	case now.Sub(*v.LastSeen) >= offlineAfter:
		return v.Name + " está fora do ar desde " + clock(*v.LastSeen, now, loc)
	}
	return v.Name + " está online (último dado há " + duration(now.Sub(*v.LastSeen)) + ")"
}

// TestMessage shows the current value of an item.
func TestMessage(v store.Server, rule store.AlertRule, now time.Time, loc *time.Location) string {
	state := "aviso desligado"
	if rule.Enabled {
		state = "aviso ligado"
	}
	if rule.Item == "daily" {
		return fmt.Sprintf("🧪 Teste · Verificação diária · %s · todo dia às %02d:%02d, %s",
			dailyText(v, now, loc), rule.AfterS/3600, rule.AfterS%3600/60, state)
	}
	head := "🧪 Teste · " + v.Name + ": "
	switch rule.Item {
	case "offline":
		if v.LastSeen == nil {
			return head + "ainda não enviou dados (" + state + ")"
		}
		ago := now.Sub(*v.LastSeen)
		if ago >= offlineAfter {
			return head + "fora do ar desde " + clock(*v.LastSeen, now, loc) + " (" + state + ")"
		}
		return head + "online, último dado há " + duration(ago) + " (" + state + ")"
	case "services":
		if v.Latest == nil || v.Latest.FailedServices == nil {
			return head + "lista de serviços indisponível (" + state + ")"
		}
		if list := *v.Latest.FailedServices; len(list) > 0 {
			return head + services(list) + " (" + state + ")"
		}
		return head + "nenhum serviço com falha (" + state + ")"
	}
	tail := fmt.Sprintf(" (limite %s, %s)", percent(rule.Threshold), state)
	value, ok := Percent(rule.Item, v.Latest)
	if !ok {
		return head + Label(rule.Item) + " sem leitura agora" + tail
	}
	return head + Label(rule.Item) + " agora em " + percent(value) + tail
}
