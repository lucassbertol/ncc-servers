package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const token = "123456789:AAH-fake_token_for_tests_0123456789abc"

func fake(t *testing.T, handle func(method string, body map[string]any) (int, string)) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prefix := "/bot" + token + "/"
		if !strings.HasPrefix(r.URL.Path, prefix) {
			w.WriteHeader(404)
			w.Write([]byte(`{"ok":false,"error_code":404,"description":"Not Found"}`))
			return
		}
		body := map[string]any{}
		json.NewDecoder(r.Body).Decode(&body)
		code, out := handle(strings.TrimPrefix(r.URL.Path, prefix), body)
		w.WriteHeader(code)
		w.Write([]byte(out))
	}))
	t.Cleanup(srv.Close)
	c := New()
	c.BaseURL = srv.URL
	return c
}

func TestValidToken(t *testing.T) {
	if !ValidToken(token) {
		t.Error("valid token refused")
	}
	for _, bad := range []string{"", "abc", "123:short", "x:" + strings.Repeat("a", 35), "1/2:" + strings.Repeat("a", 35)} {
		if ValidToken(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestGetMe(t *testing.T) {
	c := fake(t, func(m string, _ map[string]any) (int, string) {
		return 200, `{"ok":true,"result":{"id":1,"is_bot":true,"first_name":"Monitor","username":"MeuMonitorBot"}}`
	})
	bot, err := c.GetMe(context.Background(), token)
	if err != nil || bot.Username != "MeuMonitorBot" || bot.Name != "Monitor" {
		t.Fatal(bot, err)
	}
}

func TestRecentChats(t *testing.T) {
	c := fake(t, func(m string, _ map[string]any) (int, string) {
		return 200, `{"ok":true,"result":[
			{"update_id":1,"message":{"chat":{"id":42,"type":"private","first_name":"Ana","last_name":"Souza"}}},
			{"update_id":2,"message":{"chat":{"id":42,"type":"private","first_name":"Ana"}}},
			{"update_id":3,"my_chat_member":{"chat":{"id":-100123,"type":"supergroup","title":"Equipe TI"}}},
			{"update_id":4,"channel_post":{"chat":{"id":-100999,"type":"channel","title":"Avisos"}}}]}`
	})
	chats, err := c.RecentChats(context.Background(), token)
	if err != nil || len(chats) != 3 {
		t.Fatal(chats, err)
	}
	if chats[0] != (Chat{ID: 42, Title: "Ana", Type: "private"}) || chats[1].Title != "Equipe TI" || chats[2].ID != -100999 {
		t.Fatal(chats)
	}
}

func TestSendAndGetChat(t *testing.T) {
	var sent map[string]any
	c := fake(t, func(m string, body map[string]any) (int, string) {
		switch m {
		case "sendMessage":
			sent = body
			return 200, `{"ok":true,"result":{}}`
		case "getChat":
			return 200, `{"ok":true,"result":{"id":-100123,"type":"group","title":"Equipe TI"}}`
		}
		return 404, `{"ok":false,"description":"Not Found"}`
	})
	if err := c.Send(context.Background(), token, -100123, "olá"); err != nil {
		t.Fatal(err)
	}
	if sent["chat_id"] != float64(-100123) || sent["text"] != "olá" {
		t.Fatal(sent)
	}
	chat, err := c.GetChat(context.Background(), token, -100123)
	if err != nil || chat.Title != "Equipe TI" {
		t.Fatal(chat, err)
	}
}

// The address of every call carries the token, so no error may show it.
func TestErrorsNeverShowTheToken(t *testing.T) {
	c := fake(t, func(m string, _ map[string]any) (int, string) {
		return 400, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found ` + token + `"}`
	})
	err := c.Send(context.Background(), token, 1, "x")
	if err == nil || strings.Contains(err.Error(), token) || !strings.Contains(err.Error(), "chat not found") {
		t.Fatalf("got %v", err)
	}
	down := New()
	down.BaseURL = "http://127.0.0.1:1"
	err = down.Send(context.Background(), token, 1, "x")
	if err == nil || strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "bot1234") {
		t.Fatalf("connection error: %v", err)
	}
}

func TestSlowTelegram(t *testing.T) {
	c := fake(t, func(string, map[string]any) (int, string) {
		time.Sleep(300 * time.Millisecond)
		return 200, `{"ok":true,"result":{}}`
	})
	c.HTTP.Timeout = 50 * time.Millisecond
	start := time.Now()
	if err := c.Send(context.Background(), token, 1, "x"); err == nil || time.Since(start) > 250*time.Millisecond {
		t.Fatal("must give up at the timeout:", err)
	}
	if New().HTTP.Timeout != 10*time.Second {
		t.Error("default timeout must be 10 s")
	}
}

func TestTooManyRequests(t *testing.T) {
	c := fake(t, func(string, map[string]any) (int, string) {
		return 429, `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 7","parameters":{"retry_after":7}}`
	})
	err := c.Send(context.Background(), token, 1, "x")
	var wait *RetryAfter
	if !errors.As(err, &wait) || wait.Wait != 7*time.Second {
		t.Fatalf("got %v", err)
	}
}
