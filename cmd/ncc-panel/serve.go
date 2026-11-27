package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"ncc/internal/store"
	"ncc/internal/web"
)

// serve runs the panel until ctx ends.
func serve(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	listen := flags.String("listen", ":8080", "endereço e porta")
	data := flags.String("data", defaultData, "pasta de dados")
	public := flags.String("public-url", os.Getenv("NCC_PUBLIC_URL"), "endereço do painel usado pelos servidores")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *public != "" {
		if _, err := web.BaseURL(*public, ""); err != nil {
			return err
		}
	}
	st, err := store.Open(filepath.Join(*data, databaseName))
	if err != nil {
		return err
	}
	defer st.Close()

	maintain := func() {
		if err := st.Maintain(time.Now()); err != nil {
			log.Printf("manutenção do histórico: %v", err)
		}
	}
	maintain() // catches up after downtime

	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           web.New(st, web.Options{PublicURL: *public}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second, // the agent download
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	log.Printf("painel em %s", listener.Addr())

	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		case <-ticker.C:
			maintain()
		case <-ctx.Done():
			shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return srv.Shutdown(shutdown)
		}
	}
}
