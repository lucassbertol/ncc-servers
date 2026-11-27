package web

import (
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"ncc/internal/store"
)

const (
	sessionCookie = "ncc_session"
	maxFailures   = 5
	failureWindow = 5 * time.Minute
)

// limiter counts the failed logins of each address.
type limiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

func newLimiter() *limiter { return &limiter{failures: map[string][]time.Time{}} }

// attempt reserves a try for the address, counting it as a failure until
// success clears it, so that parallel requests cannot exceed the limit.
func (l *limiter) attempt(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	expired := func(t time.Time) bool { return now.Sub(t) >= failureWindow }
	for k, v := range l.failures {
		if v = slices.DeleteFunc(v, expired); len(v) == 0 {
			delete(l.failures, k)
		} else {
			l.failures[k] = v
		}
	}
	if len(l.failures[ip]) >= maxFailures {
		return false
	}
	l.failures[ip] = append(l.failures[ip], now)
	return true
}

func (l *limiter) success(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.failures, ip)
}

func (s *server) authRoutes() {
	s.mux.HandleFunc("GET /api/auth/status", s.authStatus)
	s.mux.HandleFunc("POST /api/login", requireJSON(s.login))
	s.mux.HandleFunc("POST /api/logout", requireJSON(s.logout))
}

func (s *server) loggedIn(r *http.Request) (bool, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false, nil
	}
	return s.st.ValidSession(c.Value, s.opts.Now())
}

func (s *server) requireSession(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch ok, err := s.loggedIn(r); {
		case err != nil:
			internalError(w, err)
		case !ok:
			writeError(w, http.StatusUnauthorized, "entre para continuar")
		default:
			next(w, r)
		}
	}
}

func (s *server) authStatus(w http.ResponseWriter, r *http.Request) {
	has, err := s.st.HasPassword()
	if err != nil {
		internalError(w, err)
		return
	}
	logged, err := s.loggedIn(r)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"password_set": has, "logged_in": logged})
}

func setSessionCookie(w http.ResponseWriter, value string, maxAge int) {
	// Not Secure: the panel is plain HTTP on the local network.
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: value, Path: "/",
		MaxAge: maxAge, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, 4096, &body) {
		return
	}
	has, err := s.st.HasPassword()
	if err != nil {
		internalError(w, err)
		return
	}
	if !has {
		writeError(w, http.StatusConflict, "a senha ainda não foi definida")
		return
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if !s.limiter.attempt(ip, s.opts.Now()) {
		writeError(w, http.StatusTooManyRequests, "muitas tentativas; aguarde alguns minutos")
		return
	}
	ok, err := s.st.CheckPassword(body.Password)
	if err != nil {
		internalError(w, err)
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, "senha incorreta")
		return
	}
	s.limiter.success(ip)
	id, err := s.st.CreateSession(s.opts.Now())
	if err != nil {
		internalError(w, err)
		return
	}
	setSessionCookie(w, id, int(store.SessionLifetime/time.Second))
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		if err := s.st.DeleteSession(c.Value); err != nil {
			internalError(w, err)
			return
		}
	}
	setSessionCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}
