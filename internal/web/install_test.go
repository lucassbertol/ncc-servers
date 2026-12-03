package web

import (
	"os/exec"
	"strings"
	"testing"
	"testing/fstest"
)

func TestInstallScript(t *testing.T) {
	p := newPanel(t)
	w := p.expect(request{method: "GET", path: "/install.sh"}, 200) // no session
	script := w.Body.String()
	for _, part := range []string{
		`PANEL_URL='https://192.168.0.10:8443'`, "PANEL_PIN='" + testPin + "'", `--pinnedpubkey "$PANEL_PIN"`, "NCC_PANEL_PIN=", "User=ncc-agent", "ProtectSystem=strict",
		"EnvironmentFile=/etc/ncc-agent/config", "StartLimitIntervalSec=0", "--uninstall",
	} {
		if !strings.Contains(script, part) {
			t.Errorf("script lacks %q", part)
		}
	}
	if strings.Contains(script, "__") || strings.Contains(script, "ProtectHome") {
		t.Error("unfilled placeholder or ProtectHome")
	}
	if !strings.HasSuffix(strings.TrimSpace(script), `main "$@"`) {
		t.Error("main must be called on the last line")
	}
	if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/") {
		t.Error(w.Header())
	}
	sh := exec.Command("sh", "-n")
	sh.Stdin = strings.NewReader(script)
	if out, err := sh.CombinedOutput(); err != nil {
		t.Fatalf("sh -n: %v %s", err, out)
	}
}

func TestInstallScriptArguments(t *testing.T) {
	p := newPanel(t)
	script := p.expect(request{method: "GET", path: "/install.sh"}, 200).Body.String()
	// These are rejected before anything is touched, so they run as any user.
	for _, args := range [][]string{{"--nope"}, {"--token"}, {"--token", "abc"}, {"--token", strings.Repeat("g", 64)}} {
		sh := exec.Command("sh", append([]string{"-s", "--"}, args...)...)
		sh.Stdin = strings.NewReader(script)
		if out, err := sh.CombinedOutput(); err == nil || !strings.Contains(string(out), "erro:") {
			t.Errorf("%v: %v %s", args, err, out)
		}
	}
}

func TestInstallScriptRejectsMaliciousHost(t *testing.T) {
	p := newPanel(t)
	for _, host := range []string{"$(id)", "a';reboot;'", "a b"} {
		w := p.expect(request{method: "GET", path: "/install.sh", host: host}, 400)
		if strings.Contains(w.Body.String(), host) {
			t.Errorf("%q echoed back", host)
		}
	}
}

func TestDownload(t *testing.T) {
	old := binaries
	t.Cleanup(func() { binaries = old })
	binaries = fstest.MapFS{
		"dist/ncc-agent-linux-amd64": {Data: []byte("amd")},
		"dist/secret":                {Data: []byte("no")},
	}
	p := newPanel(t)
	w := p.expect(request{method: "GET", path: "/download/ncc-agent-linux-amd64"}, 200)
	if w.Body.String() != "amd" || w.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatal(w.Body, w.Header())
	}
	for _, name := range []string{"ncc-agent-linux-arm64", "secret", ".gitkeep", "..%2Finstall.go", "%2e%2e%2fsecret"} {
		p.expect(request{method: "GET", path: "/download/" + name}, 404)
	}
}
