// Package web is the HTTP side of the panel.
package web

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"time"

	"ncc/internal/secret"
	"ncc/internal/store"
	"ncc/internal/telegram"
)

type Options struct {
	PublicURL string
	Pin       string                 // of the key of the panel, for the commands
	CAPEM     []byte                 // the authority certificate, for the browsers
	Secrets   *secret.Box            // nil when the key file is missing
	Telegram  *telegram.Client       // nil means the real Telegram
	Enqueue   func(text string) bool // the queue of Telegram messages
	Location  *time.Location         // for the times in messages
	Now       func() time.Time
}

type server struct {
	st      *store.Store
	opts    Options
	limiter *limiter
	calls   callLimit // to Telegram
	mux     *http.ServeMux
}

// New builds the panel handler.
func New(st *store.Store, opts Options) http.Handler {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Location == nil {
		opts.Location = time.Local
	}
	if opts.Enqueue == nil {
		opts.Enqueue = func(string) bool { return false }
	}
	if opts.Telegram == nil {
		opts.Telegram = telegram.New()
	}
	s := &server{st: st, opts: opts, limiter: newLimiter(), mux: http.NewServeMux()}
	s.mux.HandleFunc("POST /api/v1/metrics", s.ingest)
	s.authRoutes()
	s.serverRoutes()
	s.installRoutes()
	s.secureRoutes()
	s.telegramRoutes()
	s.alertRoutes()
	s.staticRoutes()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'")
		h.Set("X-Content-Type-Options", "nosniff")
		s.mux.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// internalError logs the cause and hides it from the client.
func internalError(w http.ResponseWriter, err error) {
	log.Print(err)
	writeError(w, http.StatusInternalServerError, "erro interno do painel")
}

// readJSON decodes exactly one JSON object, answering the request on failure.
func readJSON(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	var raw json.RawMessage
	err := dec.Decode(&raw)
	if err == nil {
		if _, more := dec.Token(); more != io.EOF {
			err = errors.Join(errors.New("trailing data"), more)
		} else if len(raw) == 0 || raw[0] != '{' {
			err = errors.New("not an object")
		} else {
			err = json.Unmarshal(raw, v)
		}
	}
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "pedido grande demais")
	case err != nil:
		writeError(w, http.StatusBadRequest, "pedido inválido")
	default:
		return true
	}
	return false
}

// requireJSON blocks cross-site form posts, which cannot set this type.
func requireJSON(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if t, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); t != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "use Content-Type: application/json")
			return
		}
		next(w, r)
	}
}
