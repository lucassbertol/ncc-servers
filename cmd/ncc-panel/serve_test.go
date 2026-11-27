package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestServeStartsAndStops(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serve(ctx, []string{"--listen", addr, "--data", t.TempDir()}) }()
	var body []byte
	for range 100 {
		if resp, err := http.Get("http://" + addr + "/api/auth/status"); err == nil {
			body, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(body) == 0 {
		t.Fatal("the panel did not answer")
	}
}

func TestServeRejectsBadPublicURL(t *testing.T) {
	for _, bad := range []string{"monitor.lan", "http://a b", "http://x/path", "http://$(id)"} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		err := serve(ctx, []string{"--listen", "127.0.0.1:0", "--data", t.TempDir(), "--public-url", bad})
		cancel()
		if err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
