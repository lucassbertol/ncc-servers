package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"ncc/internal/proto"
)

func TestLoadConfig(t *testing.T) {
	env := func(url, token string) func(string) string {
		return func(k string) string {
			return map[string]string{"NCC_PANEL_URL": url, "NCC_TOKEN": token}[k]
		}
	}
	c, err := LoadConfig(env("http://10.0.0.1:8080/", "abc"))
	if err != nil || c != (Config{PanelURL: "http://10.0.0.1:8080", Token: "abc"}) {
		t.Fatalf("got %+v %v", c, err)
	}
	for _, bad := range [][2]string{{"", "abc"}, {"http://x", ""}, {"10.0.0.1:8080", "abc"}, {"ftp://x", "abc"}, {"http://", "abc"}} {
		if _, err := LoadConfig(env(bad[0], bad[1])); err == nil {
			t.Errorf("%v: expected error", bad)
		}
	}
}

func TestSend(t *testing.T) {
	status := http.StatusNoContent
	var path, auth, ctype string
	var got proto.Sample
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, auth, ctype = r.Method+" "+r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Content-Type")
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(status)
	}))
	defer srv.Close()
	cfg := Config{PanelURL: srv.URL, Token: "tok"}
	cpu := 7.0
	if err := Send(context.Background(), srv.Client(), cfg, proto.Sample{CPUPercent: &cpu}); err != nil {
		t.Fatal(err)
	}
	if path != "POST /api/v1/metrics" || auth != "Bearer tok" || ctype != "application/json" || got.CPUPercent == nil || *got.CPUPercent != 7 {
		t.Fatalf("%s %s %s %+v", path, auth, ctype, got)
	}
	for _, status = range []int{401, 500, 200} {
		err := Send(context.Background(), srv.Client(), cfg, proto.Sample{})
		if err == nil {
			t.Errorf("%d: expected error", status)
		}
		if status == 401 && (err == nil || !strings.Contains(err.Error(), "código recusado pelo painel")) {
			t.Errorf("401 message: %v", err)
		}
	}
}

func TestRunSurvivesOutage(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var mu sync.Mutex
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests++
		if requests <= 3 {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(204)
		if requests == 6 {
			cancel()
		}
	}))
	defer srv.Close()
	var logs []string
	collections := 0
	err := Run(ctx, Config{PanelURL: srv.URL, Token: "t"},
		func(context.Context) (proto.Sample, []error) { collections++; return proto.Sample{}, nil },
		time.Millisecond,
		func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)) })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if requests < 6 || collections < 7 { // one priming collection, no queue
		t.Fatalf("requests %d collections %d", requests, collections)
	}
	if len(logs) != 2 || !strings.Contains(logs[0], "falha") || !strings.Contains(logs[1], "restabelecido") {
		t.Fatalf("logs = %q", logs)
	}
}

func TestRunDoesNotFollowRedirects(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	followed := false
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { followed = true }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	var logs []string
	Run(ctx, Config{PanelURL: srv.URL, Token: "t"},
		func(context.Context) (proto.Sample, []error) { return proto.Sample{}, nil },
		time.Millisecond,
		func(f string, a ...any) { logs = append(logs, fmt.Sprintf(f, a...)); cancel() })
	if followed || len(logs) == 0 {
		t.Fatalf("followed %v logs %q", followed, logs)
	}
}
