package web

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func (p *panel) status(c *http.Cookie) string {
	return strings.TrimSpace(p.expect(request{method: "GET", path: "/api/auth/status", cookie: c}, 200).Body.String())
}

func TestLoginFlow(t *testing.T) {
	p := newPanel(t)
	if got := p.status(nil); got != `{"logged_in":false,"password_set":false}` {
		t.Fatal(got)
	}
	p.expect(request{method: "POST", path: "/api/login", body: `{"password":"x"}`}, 409)
	cookie := p.login()
	if cookie.Name != "ncc_session" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode ||
		cookie.Path != "/" || cookie.MaxAge != 0 || !cookie.Expires.IsZero() || cookie.RawExpires != "" || !cookie.Secure {
		t.Fatalf("cookie = %+v", cookie)
	}
	if got := p.status(cookie); got != `{"logged_in":true,"password_set":true}` {
		t.Fatal(got)
	}
	p.expect(request{method: "POST", path: "/api/login", body: `{"password":"errada"}`}, 401)
	p.expect(request{method: "POST", path: "/api/login", body: `nope`}, 400)
	w := p.expect(request{method: "POST", path: "/api/logout", cookie: cookie}, 204)
	if c := w.Result().Cookies(); len(c) != 1 || c[0].MaxAge >= 0 {
		t.Fatalf("logout cookie = %v", c)
	}
	if got := p.status(cookie); got != `{"logged_in":false,"password_set":true}` {
		t.Fatal(got)
	}
}

func TestMutationsRequireJSON(t *testing.T) {
	p := newPanel(t)
	p.login()
	for _, path := range []string{"/api/login", "/api/logout"} {
		p.expect(request{method: "POST", path: path, body: `{"password":"segredo-forte"}`,
			header: map[string]string{"Content-Type": "text/plain"}}, 415)
	}
	p.expect(request{method: "POST", path: "/api/login", body: `{"password":"segredo-forte"}`,
		header: map[string]string{"Content-Type": "application/json; charset=utf-8"}}, 204)
}

func TestLoginRateLimit(t *testing.T) {
	p := newPanel(t)
	p.login()
	try := func(password, remote string, status int) {
		t.Helper()
		p.expect(request{method: "POST", path: "/api/login", body: `{"password":"` + password + `"}`, remote: remote}, status)
	}
	for i := range 5 {
		try("errada", "10.0.0.9:"+string(rune('1'+i))+"000", 401) // the port does not matter
		p.now = p.now.Add(10 * time.Second)
	}
	try("segredo-forte", "10.0.0.9:9000", 429)
	try("segredo-forte", "10.0.0.8:9000", 204)
	p.now = p.now.Add(4 * time.Minute) // 4m50s after the first failure
	try("segredo-forte", "10.0.0.9:9000", 429)
	p.now = p.now.Add(11 * time.Second)
	try("segredo-forte", "10.0.0.9:9000", 204)
}
