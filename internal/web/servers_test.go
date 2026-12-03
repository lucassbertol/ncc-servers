package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ncc/internal/proto"
)

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	return v
}

func TestStatus(t *testing.T) {
	now := time.Unix(1000, 0)
	seen := func(ago time.Duration) *time.Time { v := now.Add(-ago); return &v }
	for _, c := range []struct {
		seen *time.Time
		want string
	}{{nil, "waiting"}, {seen(0), "online"}, {seen(29 * time.Second), "online"},
		{seen(30 * time.Second), "offline"}, {seen(-time.Minute), "online"}} {
		if got := Status(c.seen, now); got != c.want {
			t.Errorf("%v: %s, want %s", c.seen, got, c.want)
		}
	}
}

func TestBaseURL(t *testing.T) {
	for _, host := range []string{"192.168.0.10:8443", "[fd00::1]:8443", "painel.lan"} {
		if got, err := BaseURL("", host); err != nil || got != "https://"+host {
			t.Errorf("%q: %q %v", host, got, err)
		}
	}
	got, err := BaseURL("https://monitor.lan:9000/", "$(id)")
	if err != nil || got != "https://monitor.lan:9000" {
		t.Errorf("public url: %q %v", got, err)
	}
	if _, err := BaseURL("http://monitor.lan:9000", ""); err == nil {
		t.Error("plain HTTP address accepted")
	}
}

func TestBaseURLRejectsInjection(t *testing.T) {
	for _, host := range []string{"a;rm -rf /", "$(id)", "a b", "", "a'b", "a\nb", "a/b", "host:123456", "[::1]x"} {
		if got, err := BaseURL("", host); err == nil {
			t.Errorf("%q accepted as %q", host, got)
		}
	}
}

func TestCommands(t *testing.T) {
	const curl = "curl -fsSLk --pinnedpubkey 'sha256//x+/=' https://10.0.0.1:8443/install.sh | sudo sh"
	base, pin := "https://10.0.0.1:8443", "sha256//x+/="
	if got := InstallCommand(base, pin, "abc"); got != curl+" -s -- --token abc" {
		t.Error(got)
	}
	if got := UpdateCommand(base, pin); got != curl {
		t.Error(got)
	}
	if got := UninstallCommand(base, pin); got != curl+" -s -- --uninstall" {
		t.Error(got)
	}
}

func TestAgentCommands(t *testing.T) {
	p := newPanel(t)
	p.expect(request{method: "GET", path: "/api/agent-commands"}, 401)
	c := p.login()
	got := decode[map[string]string](t, p.expect(request{method: "GET", path: "/api/agent-commands", cookie: c}, 200).Body.Bytes())
	if got["update"] != UpdateCommand("https://192.168.0.10:8443", testPin) ||
		got["uninstall"] != UninstallCommand("https://192.168.0.10:8443", testPin) {
		t.Fatal(got)
	}
	p.expect(request{method: "GET", path: "/api/agent-commands", cookie: c, host: "$(id)"}, 400)
}

func TestAuthorityDownload(t *testing.T) {
	p := newPanel(t)
	w := p.expect(request{method: "GET", path: "/ca.crt"}, 200)
	if w.Body.String() != "CA PEM" || w.Header().Get("Content-Type") != "application/x-x509-ca-cert" ||
		!strings.Contains(w.Header().Get("Content-Disposition"), "ncc-ca.crt") {
		t.Fatal(w.Body, w.Header())
	}
}

// Plain HTTP only sends browsers to the right address: no page, no API, no
// installer.
func TestRedirect(t *testing.T) {
	get := func(h http.Handler, method, host, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.Host = host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	h := Redirect("", "8443")
	for host, want := range map[string]string{
		"192.168.0.10:8080": "https://192.168.0.10:8443/", "painel.lan": "https://painel.lan:8443/",
		"[fd00::1]:8080": "https://[fd00::1]:8443/",
	} {
		w := get(h, "GET", host, "/")
		if w.Code != 302 || w.Header().Get("Location") != want {
			t.Errorf("%s: %d %s", host, w.Code, w.Header().Get("Location"))
		}
	}
	for _, r := range [][2]string{{"GET", "/install.sh"}, {"GET", "/download/ncc-agent-linux-amd64"},
		{"GET", "/api/servers"}, {"POST", "/api/v1/metrics"}, {"POST", "/api/login"}, {"POST", "/"}} {
		w := get(h, r[0], "192.168.0.10:8080", r[1])
		if w.Code < 400 || w.Header().Get("Location") != "" || !strings.Contains(w.Body.String(), "https") {
			t.Errorf("%v: %d %s", r, w.Code, w.Body)
		}
	}
	if w := get(h, "GET", "a b", "/"); w.Code < 400 {
		t.Error("bad host accepted")
	}
	w := get(Redirect("https://monitor.lan:8443", "8443"), "GET", "evil", "/")
	if w.Header().Get("Location") != "https://monitor.lan:8443/" {
		t.Error(w.Header())
	}
}

func TestEveryRouteRequiresSession(t *testing.T) {
	p := newPanel(t)
	server, _, _ := p.st.CreateServer("web", p.now)
	id := fmt.Sprint(server.ID)
	for _, r := range []request{
		{method: "GET", path: "/api/servers"},
		{method: "POST", path: "/api/servers", body: `{"name":"x"}`},
		{method: "GET", path: "/api/servers/" + id},
		{method: "PATCH", path: "/api/servers/" + id, body: `{"name":"x"}`},
		{method: "DELETE", path: "/api/servers/" + id},
		{method: "POST", path: "/api/servers/" + id + "/token", body: `{}`},
		{method: "GET", path: "/api/servers/" + id + "/history?range=1h"},
	} {
		p.expect(r, 401)
		r.cookie = &http.Cookie{Name: sessionCookie, Value: "forged"}
		p.expect(r, 401)
	}
	if all, _ := p.st.ListServers(); len(all) != 1 || all[0].Name != "web" {
		t.Fatal("nothing may change without a session")
	}
}

type listed struct {
	ID           int64
	Name, Status string
	SecondsSince *int64   `json:"seconds_since"`
	CPU          *float64 `json:"cpu"`
	Mem          *float64 `json:"mem"`
	Disk         *float64 `json:"disk"`
	Uptime       *uint64  `json:"uptime_seconds"`
}

func TestListOrderAndValues(t *testing.T) {
	p := newPanel(t)
	c := p.login()
	if got := strings.TrimSpace(p.expect(request{method: "GET", path: "/api/servers", cookie: c}, 200).Body.String()); got != "[]" {
		t.Fatal(got)
	}
	zeta, _, _ := p.st.CreateServer("zeta", p.now)
	beta, _, _ := p.st.CreateServer("Beta", p.now)
	p.st.CreateServer("alfa", p.now)
	cpu := 12.0
	sample := proto.Sample{CPUPercent: &cpu,
		Memory: &proto.Memory{Used: 1, Total: 2},
		Disks:  []proto.Disk{{Mount: "/", Used: 1, Total: 10}, {Mount: "/data", Used: 9, Total: 10}, {Mount: "/e"}},
		System: &proto.System{UptimeSeconds: 3600}}
	p.st.AddSample(zeta.ID, p.now.Add(-5*time.Minute), sample)
	p.st.AddSample(beta.ID, p.now.Add(-4*time.Second), sample)
	got := decode[[]listed](t, p.expect(request{method: "GET", path: "/api/servers", cookie: c}, 200).Body.Bytes())
	if len(got) != 3 || got[0].Name != "zeta" || got[1].Name != "alfa" || got[2].Name != "Beta" {
		t.Fatalf("order: %+v", got)
	}
	off, waiting, on := got[0], got[1], got[2]
	if off.Status != "offline" || *off.SecondsSince != 300 || off.CPU != nil || off.Disk != nil || off.Uptime != nil {
		t.Errorf("offline: %+v", off)
	}
	if waiting.Status != "waiting" || waiting.SecondsSince != nil || waiting.CPU != nil {
		t.Errorf("waiting: %+v", waiting)
	}
	if on.Status != "online" || *on.SecondsSince != 4 || *on.CPU != 12 || *on.Mem != 50 || *on.Disk != 90 || *on.Uptime != 3600 {
		t.Errorf("online: %+v", on)
	}
}

func TestServerLifecycle(t *testing.T) {
	p := newPanel(t)
	c := p.login()
	create := func(body string, status int) []byte {
		return p.expect(request{method: "POST", path: "/api/servers", body: body, cookie: c}, status).Body.Bytes()
	}
	type issued struct {
		ID             int64
		Token, Command string
	}
	made := decode[issued](t, create(`{"name":"web"}`, 201))
	if made.Command != InstallCommand("https://192.168.0.10:8443", testPin, made.Token) {
		t.Fatal(made.Command)
	}
	create(`{"name":"WEB"}`, 409)
	create(`{"name":" "}`, 400)
	create(`[]`, 400)
	path := fmt.Sprintf("/api/servers/%d", made.ID)

	detail := p.expect(request{method: "GET", path: path, cookie: c}, 200).Body.String()
	for _, part := range []string{`"name":"web"`, `"status":"waiting"`, `"latest":null`, `"seconds_since":null`} {
		if !strings.Contains(detail, part) {
			t.Errorf("detail lacks %s: %s", part, detail)
		}
	}
	p.expect(request{method: "PATCH", path: path, body: `{"name":"db"}`, cookie: c}, 204)
	p.expect(request{method: "PATCH", path: path, body: `{"name":""}`, cookie: c}, 400)

	fresh := decode[issued](t, p.expect(request{method: "POST", path: path + "/token", body: `{}`, cookie: c}, 200).Body.Bytes())
	if fresh.Token == made.Token || !strings.HasSuffix(fresh.Command, fresh.Token) {
		t.Fatal(fresh)
	}

	history := p.expect(request{method: "GET", path: path + "/history?range=1h", cookie: c}, 200).Body.String()
	if !strings.Contains(history, `"t":[`) || !strings.Contains(history, `"disks":{}`) {
		t.Error(history)
	}
	p.expect(request{method: "GET", path: path + "/history?range=2d", cookie: c}, 400)

	p.expect(request{method: "DELETE", path: path, cookie: c,
		header: map[string]string{"Content-Type": "text/plain"}}, 415)
	p.expect(request{method: "DELETE", path: path, cookie: c}, 204)
	for _, r := range []request{
		{method: "GET", path: path}, {method: "DELETE", path: path},
		{method: "PATCH", path: path, body: `{"name":"x"}`},
		{method: "POST", path: path + "/token", body: `{}`},
		{method: "GET", path: path + "/history?range=1h"},
		{method: "GET", path: "/api/servers/abc"},
	} {
		r.cookie = c
		p.expect(r, 404)
	}
}

func TestMaliciousHostDoesNotReachCommand(t *testing.T) {
	p := newPanel(t)
	c := p.login()
	p.expect(request{method: "POST", path: "/api/servers", body: `{"name":"web"}`, cookie: c, host: "$(id)"}, 400)
	if all, _ := p.st.ListServers(); len(all) != 0 {
		t.Fatal("no server may be created when the command cannot be built")
	}
	server, token, _ := p.st.CreateServer("db", p.now)
	p.expect(request{method: "POST", path: fmt.Sprintf("/api/servers/%d/token", server.ID), body: `{}`, cookie: c, host: "a;b"}, 400)
	if _, err := p.st.ServerIDByToken(token); err != nil {
		t.Fatal("the old code must survive a failed rotation")
	}
}

func TestPublicURL(t *testing.T) {
	p := newPanel(t, func(o *Options) { o.PublicURL = "https://monitor.lan:8443" })
	c := p.login()
	body := p.expect(request{method: "POST", path: "/api/servers", body: `{"name":"web"}`, cookie: c}, 201).Body.String()
	if !strings.Contains(body, "https://monitor.lan:8443/install.sh") {
		t.Fatal(body)
	}
}

func TestListRecentAndFailed(t *testing.T) {
	p := newPanel(t)
	c := p.login()
	add := func(name string, ago time.Duration, sample proto.Sample) {
		v, _, err := p.st.CreateServer(name, p.now)
		if err != nil {
			t.Fatal(err)
		}
		if ago >= 0 {
			if err := p.st.AddSample(v.ID, p.now.Add(-ago), sample); err != nil {
				t.Fatal(err)
			}
		}
	}
	cpu := 42.0
	two := []string{"a.service", "b.service"}
	none := []string{}
	add("two", 0, proto.Sample{CPUPercent: &cpu, FailedServices: &two})
	add("none", 0, proto.Sample{FailedServices: &none})
	add("unknown", 0, proto.Sample{})
	add("gone", 5*time.Minute, proto.Sample{CPUPercent: &cpu, FailedServices: &two})
	add("waiting", -1, proto.Sample{})
	type item struct {
		Name   string
		Disk   *float64   `json:"disk"`
		CPU    []*float64 `json:"cpu_history"`
		Failed *int       `json:"failed_services"`
	}
	body := p.expect(request{method: "GET", path: "/api/servers", cookie: c}, 200).Body.Bytes()
	got := map[string]item{}
	for _, v := range decode[[]item](t, body) {
		got[v.Name] = v
		if len(v.CPU) != 60 {
			t.Errorf("%s: %d points", v.Name, len(v.CPU))
		}
	}
	if f := got["two"].Failed; f == nil || *f != 2 {
		t.Errorf("two: %v", f)
	}
	if f := got["none"].Failed; f == nil || *f != 0 {
		t.Errorf("none: %v", f)
	}
	for _, name := range []string{"unknown", "gone", "waiting"} {
		if got[name].Failed != nil {
			t.Errorf("%s: failed services must be null", name)
		}
	}
	if got["two"].Disk != nil {
		t.Error("online without disks: disk must be null")
	}
	if v := got["two"].CPU[59]; v == nil || *v != 42 {
		t.Errorf("newest point: %v", v)
	}
	for _, v := range got["waiting"].CPU {
		if v != nil {
			t.Fatal("waiting server has history")
		}
	}
}

// The address identifies the machine, so it stays when the server is silent.
func TestListIP(t *testing.T) {
	p := newPanel(t)
	c := p.login()
	add := func(name string, ago time.Duration, sample proto.Sample) {
		v, _, err := p.st.CreateServer(name, p.now)
		if err != nil {
			t.Fatal(err)
		}
		if ago >= 0 {
			if err := p.st.AddSample(v.ID, p.now.Add(-ago), sample); err != nil {
				t.Fatal(err)
			}
		}
	}
	add("on", 0, proto.Sample{System: &proto.System{IP: "192.0.2.10"}})
	add("off", 5*time.Minute, proto.Sample{System: &proto.System{IP: "192.0.2.11"}})
	add("unknown", 0, proto.Sample{System: &proto.System{}})
	add("waiting", -1, proto.Sample{})
	type item struct {
		Name string
		IP   *string `json:"ip"`
	}
	got := map[string]*string{}
	for _, v := range decode[[]item](t, p.expect(request{method: "GET", path: "/api/servers", cookie: c}, 200).Body.Bytes()) {
		got[v.Name] = v.IP
	}
	for name, want := range map[string]string{"on": "192.0.2.10", "off": "192.0.2.11"} {
		if got[name] == nil || *got[name] != want {
			t.Errorf("%s: %v, want %s", name, got[name], want)
		}
	}
	for _, name := range []string{"unknown", "waiting"} {
		if got[name] != nil {
			t.Errorf("%s: ip must be null, got %q", name, *got[name])
		}
	}
}
