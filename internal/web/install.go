package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed assets/install.sh
var installScript string

//go:embed assets/ncc-agent.service
var agentUnit string

//go:embed all:dist
var dist embed.FS

// binaries holds the agents produced by the build, under dist/.
var binaries fs.FS = dist

// The installer and the download are public: a new server has no session, and
// neither carries any secret.
func (s *server) installRoutes() {
	s.mux.HandleFunc("GET /install.sh", s.install)
	s.mux.HandleFunc("GET /download/{name}", download)
}

func (s *server) install(w http.ResponseWriter, r *http.Request) {
	base, err := BaseURL(s.opts.PublicURL, r.Host)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	script := strings.NewReplacer(
		"__PANEL_URL__", base,
		"__PANEL_PIN__", s.opts.Pin,
		"__UNIT__", strings.TrimRight(agentUnit, "\n"),
	).Replace(installScript)
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write([]byte(script))
}

func download(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if name != "ncc-agent-linux-amd64" && name != "ncc-agent-linux-arm64" {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(binaries, "dist/"+name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Write(data)
}
