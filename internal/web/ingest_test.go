package web

import (
	"strings"
	"testing"
)

func TestIngest(t *testing.T) {
	p := newPanel(t)
	server, token, err := p.st.CreateServer("web", p.now)
	if err != nil {
		t.Fatal(err)
	}
	post := func(auth, body string, status int) {
		t.Helper()
		w := p.expect(request{method: "POST", path: "/api/v1/metrics", body: body,
			header: map[string]string{"Authorization": auth}}, status)
		if status >= 400 && !strings.Contains(w.Body.String(), `"error"`) {
			t.Errorf("error body = %s", w.Body)
		}
	}
	good := "Bearer " + token
	for _, auth := range []string{"", token, "Bearer ", "Bearer wrong", "Basic " + token} {
		post(auth, `{}`, 401)
	}
	post(good, `{"cpu_percent":`, 400)
	post(good, `{"cpu_percent":101}`, 400)
	post(good, `{}{}`, 400)
	post(good, `null`, 400)
	post(good, `{"system":{"hostname":"`+strings.Repeat("a", 70<<10)+`"}}`, 413)
	got, _ := p.st.GetServer(server.ID)
	if got.LastSeen != nil {
		t.Fatal("rejected requests must not be recorded")
	}
	post(good, `{"cpu_percent":42,"unknown_field":1}`, 204) // newer agents may send more
	got, _ = p.st.GetServer(server.ID)
	if got.LastSeen == nil || !got.LastSeen.Equal(p.now) || *got.Latest.CPUPercent != 42 {
		t.Fatalf("recorded %+v", got)
	}
}

func TestSecurityHeaders(t *testing.T) {
	p := newPanel(t)
	for _, path := range []string{"/api/auth/status", "/nothing"} {
		h := p.do(request{method: "GET", path: path}).Header()
		if h.Get("Content-Security-Policy") != "default-src 'self'; style-src 'self' 'unsafe-inline'" ||
			h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s headers = %v", path, h)
		}
	}
}
