package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"ncc/internal/secret"
	"ncc/internal/telegram"
)

const botToken = "123456789:AAH-fake_token_for_tests_0123456789abc"

type fakeTelegram struct {
	mu    sync.Mutex
	calls []string
	sent  []map[string]any
	down  bool
}

func (f *fakeTelegram) client(t *testing.T) *telegram.Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.down {
			w.WriteHeader(502)
			return
		}
		method, ok := strings.CutPrefix(r.URL.Path, "/bot"+botToken+"/")
		if !ok {
			w.WriteHeader(401)
			w.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
			return
		}
		f.calls = append(f.calls, method)
		body := map[string]any{}
		json.NewDecoder(r.Body).Decode(&body)
		switch method {
		case "getMe":
			w.Write([]byte(`{"ok":true,"result":{"first_name":"Monitor","username":"MeuMonitorBot"}}`))
		case "getChat":
			if body["chat_id"] != float64(-100123) {
				w.WriteHeader(400)
				w.Write([]byte(`{"ok":false,"description":"Bad Request: chat not found"}`))
				return
			}
			w.Write([]byte(`{"ok":true,"result":{"id":-100123,"type":"group","title":"Equipe TI"}}`))
		case "getUpdates":
			w.Write([]byte(`{"ok":true,"result":[{"update_id":1,"message":{"chat":{"id":-100123,"type":"group","title":"Equipe TI"}}}]}`))
		case "sendMessage":
			f.sent = append(f.sent, body)
			w.Write([]byte(`{"ok":true,"result":{}}`))
		}
	}))
	t.Cleanup(srv.Close)
	c := telegram.New()
	c.BaseURL = srv.URL
	return c
}

func box(t *testing.T) (*secret.Box, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "secret.key")
	os.WriteFile(p, bytes.Repeat([]byte{9}, 32), 0o600)
	b, err := secret.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	return b, p
}

func telegramPanel(t *testing.T) (*panel, *fakeTelegram, *http.Cookie) {
	f := &fakeTelegram{}
	b, _ := box(t)
	p := newPanel(t, func(o *Options) { o.Secrets = b; o.Telegram = f.client(t) })
	return p, f, p.login()
}

type tgStatus struct {
	Available, Configured, Broken bool
	Bot                           string
	ChatID                        string `json:"chat_id"`
	ChatTitle                     string `json:"chat_title"`
}

func (p *panel) tgStatus(c *http.Cookie) tgStatus {
	p.t.Helper()
	return decode[tgStatus](p.t, p.expect(request{method: "GET", path: "/api/telegram", cookie: c}, 200).Body.Bytes())
}

func TestTelegramSaveAndStatus(t *testing.T) {
	p, f, c := telegramPanel(t)
	if s := p.tgStatus(c); !s.Available || s.Configured {
		t.Fatal(s)
	}
	body := p.expect(request{method: "PUT", path: "/api/telegram", body: `{"token":"` + botToken + `","chat_id":"-100123"}`, cookie: c}, 200).Body.String()
	if strings.Contains(body, botToken) {
		t.Fatal("the token went back to the browser")
	}
	s := p.tgStatus(c)
	if !s.Configured || s.Bot != "MeuMonitorBot" || s.ChatID != "-100123" || s.ChatTitle != "Equipe TI" {
		t.Fatal(s)
	}
	stored, _, _ := p.st.Setting("telegram")
	if stored == "" || strings.Contains(stored, "123456789") || strings.Contains(stored, "Equipe") {
		t.Fatalf("stored in the clear: %q", stored)
	}
	if !strings.Contains(strings.Join(f.calls, " "), "getMe getChat") {
		t.Fatal("token and chat must be checked before saving:", f.calls)
	}
}

func TestTelegramKeepsTokenWhenEmpty(t *testing.T) {
	p, _, c := telegramPanel(t)
	p.expect(request{method: "PUT", path: "/api/telegram", body: `{"token":"","chat_id":"-100123"}`, cookie: c}, 400)
	p.expect(request{method: "PUT", path: "/api/telegram", body: `{"token":"` + botToken + `","chat_id":"-100123"}`, cookie: c}, 200)
	p.expect(request{method: "PUT", path: "/api/telegram", body: `{"token":"","chat_id":"-100123"}`, cookie: c}, 200)
	p.expect(request{method: "POST", path: "/api/telegram/test", body: `{}`, cookie: c}, 204)
}

func TestTelegramRejects(t *testing.T) {
	p, f, c := telegramPanel(t)
	for body, status := range map[string]int{
		`{"token":"abc","chat_id":"-100123"}`:                                            400,
		`{"token":"` + botToken + `","chat_id":"x"}`:                                     400,
		`{"token":"` + botToken + `","chat_id":"0"}`:                                     400,
		`{"token":"` + botToken + `","chat_id":"-555"}`:                                  400, // the bot does not reach it
		`{"token":"999999999:AAH-wrong_token_for_tests_0123456789","chat_id":"-100123"}`: 400,
	} {
		w := p.expect(request{method: "PUT", path: "/api/telegram", body: body, cookie: c}, status)
		if strings.Contains(w.Body.String(), "999999999:") || strings.Contains(w.Body.String(), botToken) {
			t.Errorf("token in the error: %s", w.Body)
		}
	}
	if p.tgStatus(c).Configured {
		t.Fatal("nothing invalid may be saved")
	}
	f.down = true
	w := p.expect(request{method: "PUT", path: "/api/telegram", body: `{"token":"` + botToken + `","chat_id":"-100123"}`, cookie: c}, 502)
	if !strings.Contains(w.Body.String(), "Telegram") {
		t.Fatal(w.Body)
	}
}

func TestTelegramChatsTestAndRemove(t *testing.T) {
	p, f, c := telegramPanel(t)
	p.expect(request{method: "POST", path: "/api/telegram/test", body: `{}`, cookie: c}, 409)
	chats := p.expect(request{method: "POST", path: "/api/telegram/chats", body: `{"token":"` + botToken + `"}`, cookie: c}, 200).Body.String()
	if !strings.Contains(chats, `"id":"-100123"`) || !strings.Contains(chats, "Equipe TI") {
		t.Fatal(chats)
	}
	p.expect(request{method: "PUT", path: "/api/telegram", body: `{"token":"` + botToken + `","chat_id":"-100123"}`, cookie: c}, 200)
	p.expect(request{method: "POST", path: "/api/telegram/chats", body: `{}`, cookie: c}, 200) // stored token
	p.expect(request{method: "POST", path: "/api/telegram/test", body: `{}`, cookie: c}, 204)
	if len(f.sent) != 1 || f.sent[0]["chat_id"] != float64(-100123) {
		t.Fatal(f.sent)
	}
	p.expect(request{method: "DELETE", path: "/api/telegram", cookie: c}, 204)
	if p.tgStatus(c).Configured {
		t.Fatal("still configured")
	}
}

func TestTelegramRateLimit(t *testing.T) {
	p, _, c := telegramPanel(t)
	p.expect(request{method: "PUT", path: "/api/telegram", body: `{"token":"` + botToken + `","chat_id":"-100123"}`, cookie: c}, 200)
	for range 5 {
		p.expect(request{method: "POST", path: "/api/telegram/test", body: `{}`, cookie: c}, 204)
	}
	p.expect(request{method: "POST", path: "/api/telegram/chats", body: `{}`, cookie: c}, 429)
	p.now = p.now.Add(61 * time.Second)
	p.expect(request{method: "POST", path: "/api/telegram/test", body: `{}`, cookie: c}, 204)
}

func TestTelegramWithoutKey(t *testing.T) {
	p := newPanel(t)
	c := p.login()
	if s := p.tgStatus(c); s.Available {
		t.Fatal(s)
	}
	p.expect(request{method: "PUT", path: "/api/telegram", body: `{"token":"` + botToken + `","chat_id":"-100123"}`, cookie: c}, 503)
}

// A replaced or lost key leaves an unreadable configuration: the screen must
// ask for a new one, not fail.
func TestTelegramWithOtherKey(t *testing.T) {
	p, _, c := telegramPanel(t)
	p.expect(request{method: "PUT", path: "/api/telegram", body: `{"token":"` + botToken + `","chat_id":"-100123"}`, cookie: c}, 200)
	other, _ := box(t)
	os.WriteFile(filepath.Join(t.TempDir(), "x"), nil, 0o600)
	p2 := &panel{t: t, st: p.st, now: p.now}
	p2.handler = New(p.st, Options{Now: func() time.Time { return p2.now }, Secrets: otherKey(t, other)})
	s := p2.tgStatus(c)
	if !s.Broken || s.Configured {
		t.Fatal(s)
	}
	p2.expect(request{method: "POST", path: "/api/telegram/test", body: `{}`, cookie: c}, 409)
}

func otherKey(t *testing.T, _ *secret.Box) *secret.Box {
	p := filepath.Join(t.TempDir(), "other.key")
	os.WriteFile(p, bytes.Repeat([]byte{1}, 32), 0o600)
	b, _ := secret.Load(p)
	return b
}

func TestTelegramRoutesNeedSession(t *testing.T) {
	p, _, _ := telegramPanel(t)
	for _, r := range []request{
		{method: "GET", path: "/api/telegram"},
		{method: "PUT", path: "/api/telegram", body: `{}`},
		{method: "DELETE", path: "/api/telegram"},
		{method: "POST", path: "/api/telegram/chats", body: `{}`},
		{method: "POST", path: "/api/telegram/test", body: `{}`},
	} {
		p.expect(r, 401)
	}
}
