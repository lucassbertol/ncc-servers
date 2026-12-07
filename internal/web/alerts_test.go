package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"ncc/internal/proto"
)

type alertRow struct {
	Item      string
	Label     string
	Enabled   bool
	Threshold *float64
	AfterS    int     `json:"after_s"`
	RemindS   int     `json:"remind_s"`
	Firing    *string `json:"firing_since"`
}

type alertsAnswer struct {
	Telegram struct {
		Configured bool
		Chat       string
	}
	Items []alertRow
}

func alertsPanel(t *testing.T) (*panel, *fakeTelegram, *http.Cookie, string, *[]string) {
	queued := &[]string{}
	f := &fakeTelegram{}
	b, _ := box(t)
	p := newPanel(t, func(o *Options) {
		o.Secrets, o.Telegram = b, f.client(t)
		o.Enqueue = func(text string) bool { *queued = append(*queued, text); return true }
	})
	c := p.login()
	v, _, _ := p.st.CreateServer("FOG", p.now)
	cpu := 42.0
	p.st.AddSample(v.ID, p.now, proto.Sample{CPUPercent: &cpu, Disks: []proto.Disk{{Mount: "/dados", Used: 9, Total: 10}}})
	return p, f, c, fmt.Sprintf("/api/servers/%d/alerts", v.ID), queued
}

func TestAlertSettings(t *testing.T) {
	p, _, c, path, _ := alertsPanel(t)
	got := decode[alertsAnswer](t, p.expect(request{method: "GET", path: path, cookie: c}, 200).Body.Bytes())
	var items []string
	for _, i := range got.Items {
		items = append(items, i.Item)
	}
	if strings.Join(items, " ") != "offline cpu mem swap disk:/dados services daily" || got.Telegram.Configured {
		t.Fatal(items, got.Telegram)
	}
	if got.Items[1].Label != "CPU" || *got.Items[1].Threshold != 90 || got.Items[1].AfterS != 300 || got.Items[1].RemindS != 600 ||
		got.Items[0].Threshold != nil || got.Items[3].Enabled {
		t.Fatalf("%+v", got.Items)
	}
	p.expect(request{method: "PUT", path: path, cookie: c,
		body: `{"items":[{"item":"cpu","enabled":true,"threshold":80,"after_s":60,"remind_s":0},{"item":"disk:/dados","enabled":false,"threshold":95,"after_s":0,"remind_s":3600}]}`}, 200)
	got = decode[alertsAnswer](t, p.expect(request{method: "GET", path: path, cookie: c}, 200).Body.Bytes())
	if *got.Items[1].Threshold != 80 || got.Items[1].RemindS != 0 || got.Items[4].Enabled || got.Items[2].AfterS != 300 {
		t.Fatalf("%+v", got.Items)
	}
	for _, body := range []string{
		`{"items":[{"item":"cpu","enabled":true,"threshold":150,"after_s":60,"remind_s":600}]}`,
		`{"items":[{"item":"disk:/outro","enabled":true,"threshold":90,"after_s":0,"remind_s":600}]}`,
		`{"items":[{"item":"rede","enabled":true,"threshold":90,"after_s":0,"remind_s":600}]}`,
		`{"items":[]}`,
	} {
		p.expect(request{method: "PUT", path: path, cookie: c, body: body}, 400)
	}
	p.expect(request{method: "PUT", path: path, cookie: c,
		body: `{"items":[{"item":"daily","enabled":true,"threshold":55,"after_s":30600,"remind_s":600}]}`}, 400) // reminders do not apply
	p.expect(request{method: "PUT", path: path, cookie: c,
		body: `{"items":[{"item":"daily","enabled":true,"threshold":55,"after_s":30600,"remind_s":0}]}`}, 200)
	got = decode[alertsAnswer](t, p.expect(request{method: "GET", path: path, cookie: c}, 200).Body.Bytes())
	if d := got.Items[6]; d.Item != "daily" || !d.Enabled || d.AfterS != 30600 || d.Threshold != nil {
		t.Fatalf("%+v", d)
	}
	p.expect(request{method: "GET", path: "/api/servers/99/alerts", cookie: c}, 404)
}

func TestAlertTest(t *testing.T) {
	p, _, c, path, queued := alertsPanel(t)
	p.expect(request{method: "POST", path: path + "/test", cookie: c, body: `{"item":"cpu"}`}, 409) // no Telegram yet
	p.expect(request{method: "PUT", path: "/api/telegram", body: `{"token":"` + botToken + `","chat_id":"-100123"}`, cookie: c}, 200)
	got := decode[alertsAnswer](t, p.expect(request{method: "GET", path: path, cookie: c}, 200).Body.Bytes())
	if !got.Telegram.Configured || got.Telegram.Chat != "Equipe TI" {
		t.Fatal(got.Telegram)
	}
	for range 7 { // not limited like the Telegram settings
		p.expect(request{method: "POST", path: path + "/test", cookie: c, body: `{"item":"cpu"}`}, 202)
	}
	if len(*queued) != 7 || (*queued)[0] != "🧪 Teste · FOG: CPU agora em 42% (limite 90%, aviso ligado)" {
		t.Fatal(*queued)
	}
	p.expect(request{method: "POST", path: path + "/test", cookie: c, body: `{"item":"rede"}`}, 400)
}

func TestAlertRoutesNeedSession(t *testing.T) {
	p, _, _, path, _ := alertsPanel(t)
	p.expect(request{method: "GET", path: path}, 401)
	p.expect(request{method: "PUT", path: path, body: `{}`}, 401)
	p.expect(request{method: "POST", path: path + "/test", body: `{}`}, 401)
}

func TestTelegramSenderAndReady(t *testing.T) {
	f := &fakeTelegram{}
	b, _ := box(t)
	client := f.client(t)
	p := newPanel(t, func(o *Options) { o.Secrets, o.Telegram = b, client })
	c := p.login()
	ready, send := TelegramReady(p.st, b), TelegramSender(p.st, b, client)
	if ready() || send(t.Context(), "x") == nil {
		t.Fatal("not configured yet")
	}
	p.expect(request{method: "PUT", path: "/api/telegram", body: `{"token":"` + botToken + `","chat_id":"-100123"}`, cookie: c}, 200)
	if !ready() || send(t.Context(), "olá") != nil || len(f.sent) != 1 || f.sent[0]["text"] != "olá" {
		t.Fatal(ready(), f.sent)
	}
}
