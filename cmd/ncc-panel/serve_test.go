package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func freeAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// trusting is a client that, like a browser with the authority imported,
// verifies the certificate of the panel.
func trusting(dir string) *http.Client {
	pool := x509.NewCertPool()
	data, _ := os.ReadFile(filepath.Join(dir, "ca.crt"))
	pool.AppendCertsFromPEM(data)
	return &http.Client{
		Transport:     &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func TestServeStartsAndStops(t *testing.T) {
	dir := t.TempDir()
	secure, plain := freeAddress(t), freeAddress(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, []string{"--listen", secure, "--redirect", plain, "--data", dir}) }()
	var body []byte
	var err error
	for range 200 {
		var resp *http.Response
		if resp, err = trusting(dir).Get("https://" + secure + "/api/auth/status"); err == nil {
			body, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(body) == 0 {
		t.Fatal("the panel did not answer over HTTPS:", err)
	}
	resp, err := trusting(dir).Get("http://" + plain + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	_, port, _ := net.SplitHostPort(secure)
	if resp.StatusCode != 302 || resp.Header.Get("Location") != "https://127.0.0.1:"+port+"/" {
		t.Fatal(resp.StatusCode, resp.Header)
	}

	var out bytes.Buffer
	if err := certificate([]string{"--data", dir}, &out); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"sha256//", "Impressão digital", filepath.Join(dir, "ca.crt")} {
		if !strings.Contains(out.String(), part) {
			t.Errorf("output lacks %q: %s", part, out.String())
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestServeWithoutRedirect(t *testing.T) {
	dir := t.TempDir()
	secure := freeAddress(t)
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if err := serve(ctx, []string{"--listen", secure, "--redirect", "off", "--data", dir}); err != nil {
		t.Fatal(err)
	}
}

func TestCertificateBeforeFirstStart(t *testing.T) {
	dir := t.TempDir()
	if err := certificate([]string{"--data", dir}, io.Discard); err == nil {
		t.Fatal("expected an error")
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatal("the command must not create anything")
	}
}

func TestServeRejectsBadPublicURL(t *testing.T) {
	for _, bad := range []string{"monitor.lan", "http://monitor.lan:8080", "https://a b", "https://x/path", "https://$(id)"} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		err := serve(ctx, []string{"--listen", "127.0.0.1:0", "--redirect", "off", "--data", t.TempDir(), "--public-url", bad})
		cancel()
		if err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
