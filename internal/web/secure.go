package web

import (
	"net"
	"net/http"
	"strings"
)

// secureRoutes serves what concerns the certificate and the agents.
func (s *server) secureRoutes() {
	// The authority certificate is not secret.
	s.mux.HandleFunc("GET /ca.crt", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-x509-ca-cert")
		w.Header().Set("Content-Disposition", `attachment; filename="ncc-ca.crt"`)
		w.Write(s.opts.CAPEM)
	})
	s.mux.HandleFunc("GET /api/agent-commands", s.requireSession(func(w http.ResponseWriter, r *http.Request) {
		base, err := BaseURL(s.opts.PublicURL, r.Host)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"update":    UpdateCommand(base, s.opts.Pin),
			"uninstall": UninstallCommand(base, s.opts.Pin),
		})
	}))
}

// Redirect is all that plain HTTP does: it sends a browser that asks for the
// panel to the HTTPS address. Nothing else is served or accepted.
func Redirect(publicURL, httpsPort string) http.Handler {
	const refusal = "Este painel só funciona em https."
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method != http.MethodGet && r.Method != http.MethodHead) || r.URL.Path != "/" {
			http.Error(w, refusal, http.StatusNotFound)
			return
		}
		host := r.Host
		if name, _, err := net.SplitHostPort(host); err == nil {
			host = name
		} else {
			host = strings.Trim(host, "[]")
		}
		base, err := BaseURL(publicURL, net.JoinHostPort(host, httpsPort))
		if err != nil {
			http.Error(w, refusal, http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, base+"/", http.StatusFound)
	})
}
