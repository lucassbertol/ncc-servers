package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ncc/internal/store"
)

const testPin = "sha256//47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU="

type panel struct {
	t       *testing.T
	st      *store.Store
	handler http.Handler
	now     time.Time
}

func newPanel(t *testing.T, opts ...func(*Options)) *panel {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	p := &panel{t: t, st: st, now: time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)}
	o := Options{Now: func() time.Time { return p.now }, Pin: testPin, CAPEM: []byte("CA PEM")}
	for _, f := range opts {
		f(&o)
	}
	p.handler = New(st, o)
	return p
}

type request struct {
	method, path, body string
	header             map[string]string
	cookie             *http.Cookie
	remote, host       string
}

func (p *panel) do(r request) *httptest.ResponseRecorder {
	p.t.Helper()
	var body io.Reader
	if r.body != "" {
		body = strings.NewReader(r.body)
	}
	req := httptest.NewRequest(r.method, r.path, body)
	if r.method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range r.header {
		req.Header.Set(k, v)
	}
	if r.cookie != nil {
		req.AddCookie(r.cookie)
	}
	if r.remote != "" {
		req.RemoteAddr = r.remote
	}
	req.Host = "192.168.0.10:8443"
	if r.host != "" {
		req.Host = r.host
	}
	w := httptest.NewRecorder()
	p.handler.ServeHTTP(w, req)
	return w
}

func (p *panel) expect(r request, status int) *httptest.ResponseRecorder {
	p.t.Helper()
	w := p.do(r)
	if w.Code != status {
		p.t.Fatalf("%s %s = %d %s, want %d", r.method, r.path, w.Code, w.Body, status)
	}
	return w
}

// login sets the password and returns a session cookie.
func (p *panel) login() *http.Cookie {
	p.t.Helper()
	if err := p.st.SetPassword("segredo-forte"); err != nil {
		p.t.Fatal(err)
	}
	w := p.expect(request{method: "POST", path: "/api/login", body: `{"password":"segredo-forte"}`}, 204)
	return w.Result().Cookies()[0]
}
