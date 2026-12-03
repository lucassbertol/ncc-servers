package web

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"ncc/internal/proto"
	"ncc/internal/store"
)

type summary struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Status       string   `json:"status"`
	SecondsSince *int64   `json:"seconds_since"`
	CPU          *float64 `json:"cpu"`
	Mem          *float64 `json:"mem"`
	Disk         *float64 `json:"disk"` // the fullest partition
	Uptime       *uint64  `json:"uptime_seconds"`
	// CPU of each minute of the last hour, oldest first.
	CPUHistory     []*float64 `json:"cpu_history"`
	FailedServices *int       `json:"failed_services"` // how many
	IP             *string    `json:"ip"`              // also for silent servers
}

type detail struct {
	ID           int64         `json:"id"`
	Name         string        `json:"name"`
	Status       string        `json:"status"`
	SecondsSince *int64        `json:"seconds_since"`
	Latest       *proto.Sample `json:"latest"`
}

type issued struct {
	ID      int64  `json:"id"`
	Token   string `json:"token"`
	Command string `json:"command"`
}

func (s *server) serverRoutes() {
	route := func(pattern string, h http.HandlerFunc) {
		if !strings.HasPrefix(pattern, "GET ") {
			h = requireJSON(h)
		}
		s.mux.HandleFunc(pattern, s.requireSession(h))
	}
	route("GET /api/servers", s.list)
	route("POST /api/servers", s.create)
	route("GET /api/servers/{id}", s.withID(s.show))
	route("PATCH /api/servers/{id}", s.withID(s.rename))
	route("DELETE /api/servers/{id}", s.withID(s.remove))
	route("POST /api/servers/{id}/token", s.withID(s.rotate))
	route("GET /api/servers/{id}/history", s.withID(s.history))
}

func (s *server) withID(h func(http.ResponseWriter, *http.Request, int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			storeError(w, store.ErrNotFound)
			return
		}
		h(w, r, id)
	}
}

func storeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, store.ErrNameTaken):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, store.ErrInvalidName), errors.Is(err, store.ErrBadRange):
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		internalError(w, err)
	}
}

func secondsSince(lastSeen *time.Time, now time.Time) *int64 {
	if lastSeen == nil {
		return nil
	}
	v := max(0, int64(now.Sub(*lastSeen)/time.Second))
	return &v
}

func share(used, total uint64) *float64 {
	if total == 0 {
		return nil
	}
	v := float64(used) / float64(total) * 100
	return &v
}

func summarize(v store.Server, now time.Time) summary {
	out := summary{ID: v.ID, Name: v.Name, Status: Status(v.LastSeen, now), SecondsSince: secondsSince(v.LastSeen, now)}
	l := v.Latest
	if l != nil && l.System != nil && l.System.IP != "" {
		out.IP = &l.System.IP
	}
	if out.Status != "online" || l == nil {
		return out
	}
	out.CPU = l.CPUPercent
	if l.Memory != nil {
		out.Mem = share(l.Memory.Used, l.Memory.Total)
	}
	for _, d := range l.Disks {
		if p := share(d.Used, d.Total); p != nil && (out.Disk == nil || *p > *out.Disk) {
			out.Disk = p
		}
	}
	if l.System != nil {
		out.Uptime = &l.System.UptimeSeconds
	}
	if l.FailedServices != nil {
		n := len(*l.FailedServices)
		out.FailedServices = &n
	}
	return out
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	servers, err := s.st.ListServers() // ordered by name
	if err != nil {
		internalError(w, err)
		return
	}
	now := s.opts.Now()
	recent, err := s.st.RecentCPU(now)
	if err != nil {
		internalError(w, err)
		return
	}
	out := make([]summary, len(servers))
	for i, v := range servers {
		out[i] = summarize(v, now)
		if out[i].CPUHistory = recent[v.ID]; out[i].CPUHistory == nil {
			out[i].CPUHistory = make([]*float64, store.RecentPoints)
		}
	}
	rank := func(v summary) int {
		if v.Status == "offline" {
			return 0
		}
		return 1
	}
	slices.SortStableFunc(out, func(a, b summary) int { return rank(a) - rank(b) })
	writeJSON(w, http.StatusOK, out)
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, 4096, &body) {
		return
	}
	base, err := BaseURL(s.opts.PublicURL, r.Host)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	v, token, err := s.st.CreateServer(body.Name, s.opts.Now())
	if err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, issued{v.ID, token, InstallCommand(base, s.opts.Pin, token)})
}

func (s *server) show(w http.ResponseWriter, r *http.Request, id int64) {
	v, err := s.st.GetServer(id)
	if err != nil {
		storeError(w, err)
		return
	}
	now := s.opts.Now()
	writeJSON(w, http.StatusOK, detail{v.ID, v.Name, Status(v.LastSeen, now), secondsSince(v.LastSeen, now), v.Latest})
}

func (s *server) rename(w http.ResponseWriter, r *http.Request, id int64) {
	var body struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, 4096, &body) {
		return
	}
	if err := s.st.RenameServer(id, body.Name); err != nil {
		storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) remove(w http.ResponseWriter, r *http.Request, id int64) {
	if err := s.st.DeleteServer(id); err != nil {
		storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) rotate(w http.ResponseWriter, r *http.Request, id int64) {
	base, err := BaseURL(s.opts.PublicURL, r.Host)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	token, err := s.st.RotateToken(id)
	if err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, issued{id, token, InstallCommand(base, s.opts.Pin, token)})
}

func (s *server) history(w http.ResponseWriter, r *http.Request, id int64) {
	h, err := s.st.History(id, r.URL.Query().Get("range"), s.opts.Now())
	if err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}
