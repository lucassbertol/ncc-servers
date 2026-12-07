package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"ncc/internal/alerts"
	"ncc/internal/certs"
	"ncc/internal/notify"
	"ncc/internal/proto"
	"ncc/internal/store"
	"ncc/internal/web"
)

// serve runs the panel until ctx ends.
func serve(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	listen := flags.String("listen", ":8443", "endereço e porta do HTTPS")
	redirect := flags.String("redirect", ":8080", "porta em HTTP que só redireciona; \"off\" desliga")
	data := flags.String("data", defaultData, "pasta de dados")
	secretKey := flags.String("secret-key", "/etc/ncc-panel/secret.key", "arquivo de chave que protege a configuração do Telegram")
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

	if err := st.EndInsecureSessions(); err != nil {
		return err
	}
	certificates, err := certs.Open(*data, certs.LocalNames(*public), time.Now(), log.Printf)
	if err != nil {
		return err
	}

	maintain := func() {
		if err := st.Maintain(time.Now()); err != nil {
			log.Printf("manutenção do histórico: %v", err)
		}
		// The address of the machine may change, and certificates expire.
		changed, err := certificates.Refresh(certs.LocalNames(*public), time.Now())
		if err != nil {
			log.Printf("certificado: %v", err)
		} else if changed {
			log.Print("certificado reemitido")
		}
	}
	maintain() // catches up after downtime

	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	defer listener.Close()
	secrets := loadSecrets(*secretKey, log.Printf)
	// One bot: messages go out one at a time, 3 s apart.
	queue := notify.New(web.TelegramSender(st, secrets, nil), 3*time.Second, 500, log.Printf)
	queueCtx, stopQueue := context.WithCancel(ctx)
	defer stopQueue()
	go queue.Run(queueCtx)
	engine := &alerts.Engine{St: st, Enqueue: queue.Enqueue, Ready: web.TelegramReady(st, secrets),
		Started: time.Now(), Location: time.Local}
	main := newServer(web.New(st, web.Options{PublicURL: *public, Pin: certificates.Pin(), CAPEM: certificates.CAPEM(),
		Secrets: secrets, Enqueue: queue.Enqueue}))
	main.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: certificates.GetCertificate}
	servers := []*http.Server{main}
	done := make(chan error, 2)

	if *redirect != "" && *redirect != "off" {
		_, port, err := net.SplitHostPort(listener.Addr().String())
		if err != nil {
			return err
		}
		plain, err := net.Listen("tcp", *redirect)
		if err != nil {
			return err
		}
		secondary := newServer(web.Redirect(*public, port))
		servers = append(servers, secondary)
		go func() { done <- secondary.Serve(plain) }()
		log.Printf("redirecionamento para https em %s", plain.Addr())
	}
	go func() { done <- main.ServeTLS(listener, "", "") }()
	log.Printf("painel em https, %s", listener.Addr())

	shutdown := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var errs []error
		for _, s := range servers {
			errs = append(errs, s.Shutdown(ctx))
		}
		return errors.Join(errs...)
	}
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	checks := time.NewTicker(proto.Interval)
	defer checks.Stop()
	for {
		select {
		case err := <-done:
			shutdown()
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		case <-ticker.C:
			maintain()
		case <-checks.C:
			if err := engine.Tick(time.Now()); err != nil {
				log.Printf("avisos: %v", err)
			}
		case <-ctx.Done():
			return shutdown()
		}
	}
}

func newServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second, // the agent download
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
}
