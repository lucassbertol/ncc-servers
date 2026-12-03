//go:build e2e

// Package e2e runs the built panel and agent together.
package e2e

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

type server struct {
	Status string
	CPU    *float64
	Mem    *float64
	Disk   *float64
}

func start(t *testing.T, env []string, name string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	return cmd
}

func TestEndToEnd(t *testing.T) {
	const panelBin = "../../bin/ncc-panel"
	agentBin := "../../internal/web/dist/ncc-agent-linux-" + runtime.GOARCH
	data := t.TempDir()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	base := "https://" + addr
	start(t, nil, panelBin, "serve", "--listen", addr, "--redirect", "off", "--data", data)
	// Like a browser with the authority imported, the client verifies the panel.
	roots := x509.NewCertPool()
	for attempt := 0; ; attempt++ {
		if pem, err := os.ReadFile(filepath.Join(data, "ca.crt")); err == nil && roots.AppendCertsFromPEM(pem) {
			break
		}
		if attempt == 100 {
			t.Fatal("no certificate")
		}
		time.Sleep(100 * time.Millisecond)
	}

	set := exec.Command(panelBin, "set-password", "--data", data)
	set.Stdin = strings.NewReader("senha-de-teste\n")
	if out, err := set.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}}
	call := func(method, path, body string, status int, into any) {
		t.Helper()
		var resp *http.Response
		for attempt := 0; ; attempt++ {
			req, _ := http.NewRequest(method, base+path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			resp, err = client.Do(req)
			if err == nil {
				break
			}
			if attempt == 50 {
				t.Fatal(err)
			}
			time.Sleep(100 * time.Millisecond)
		}
		defer resp.Body.Close()
		content, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != status {
			t.Fatalf("%s %s = %d %s", method, path, resp.StatusCode, content)
		}
		if into != nil {
			if err := json.Unmarshal(content, into); err != nil {
				t.Fatal(err)
			}
		}
	}
	call("POST", "/api/login", `{"password":"senha-de-teste"}`, 204, nil)
	var created struct{ Token string }
	call("POST", "/api/servers", `{"name":"teste"}`, 201, &created)

	shown, err := exec.Command(panelBin, "certificate", "--data", data).Output()
	if err != nil {
		t.Fatal(err)
	}
	pin := regexp.MustCompile(`sha256//\S+`).FindString(string(shown))
	agent := start(t, []string{"NCC_PANEL_URL=" + base, "NCC_PANEL_PIN=" + pin, "NCC_TOKEN=" + created.Token}, agentBin)

	waitFor := func(limit time.Duration, ready func(server) bool) {
		t.Helper()
		var got []server
		for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(time.Second) {
			call("GET", "/api/servers", "", 200, &got)
			if len(got) == 1 && ready(got[0]) {
				return
			}
		}
		t.Fatalf("timed out after %v: %+v", limit, got)
	}
	waitFor(40*time.Second, func(s server) bool {
		return s.Status == "online" && s.CPU != nil && s.Mem != nil && s.Disk != nil
	})
	agent.Process.Kill()
	waitFor(45*time.Second, func(s server) bool { return s.Status == "offline" })
}
