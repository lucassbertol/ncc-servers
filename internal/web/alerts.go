package web

import (
	"net/http"
	"slices"
	"time"

	"ncc/internal/alerts"
	"ncc/internal/store"
)

type alertItem struct {
	Item        string     `json:"item"`
	Label       string     `json:"label"`
	Enabled     bool       `json:"enabled"`
	Threshold   *float64   `json:"threshold"` // null for items without a limit
	AfterS      int        `json:"after_s"`
	RemindS     int        `json:"remind_s"`
	FiringSince *time.Time `json:"firing_since"`
}

func (s *server) alertRoutes() {
	s.mux.HandleFunc("GET /api/servers/{id}/alerts", s.requireSession(s.withID(s.alertSettings)))
	s.mux.HandleFunc("PUT /api/servers/{id}/alerts", s.requireSession(requireJSON(s.withID(s.saveAlerts))))
	s.mux.HandleFunc("POST /api/servers/{id}/alerts/test", s.requireSession(requireJSON(s.withID(s.testAlert))))
}

// serverRules is the current rule of every item of a server.
func (s *server) serverRules(id int64) (store.Server, []store.AlertRule, error) {
	v, err := s.st.GetServer(id)
	if err != nil {
		return v, nil, err
	}
	stored, err := s.st.AlertRules(id)
	return v, alerts.ItemsFor(v.Latest, stored), err
}

func (s *server) alertSettings(w http.ResponseWriter, r *http.Request, id int64) {
	_, rules, err := s.serverRules(id)
	if err != nil {
		storeError(w, err)
		return
	}
	states, err := s.st.AlertStates(id)
	if err != nil {
		internalError(w, err)
		return
	}
	firing := alerts.Firing(states)
	items := make([]alertItem, len(rules))
	for i, rule := range rules {
		items[i] = alertItem{Item: rule.Item, Label: alerts.Label(rule.Item), Enabled: rule.Enabled,
			AfterS: rule.AfterS, RemindS: rule.RemindS}
		if alerts.HasThreshold(rule.Item) {
			items[i].Threshold = &rule.Threshold
		}
		if since, ok := firing[rule.Item]; ok && rule.Enabled {
			items[i].FiringSince = &since
		}
	}
	cfg, found, broken, err := s.loadTelegram()
	if err != nil {
		internalError(w, err)
		return
	}
	telegram := map[string]any{"configured": found && !broken, "chat": ""}
	if found && !broken {
		telegram["chat"] = cfg.ChatTitle
	}
	writeJSON(w, http.StatusOK, map[string]any{"telegram": telegram, "items": items})
}

func (s *server) saveAlerts(w http.ResponseWriter, r *http.Request, id int64) {
	var body struct {
		Items []struct {
			Item      string  `json:"item"`
			Enabled   bool    `json:"enabled"`
			Threshold float64 `json:"threshold"`
			AfterS    int     `json:"after_s"`
			RemindS   int     `json:"remind_s"`
		} `json:"items"`
	}
	if !readJSON(w, r, 64<<10, &body) {
		return
	}
	_, current, err := s.serverRules(id)
	if err != nil {
		storeError(w, err)
		return
	}
	if len(body.Items) == 0 {
		writeError(w, http.StatusBadRequest, "nenhum item informado")
		return
	}
	rules := make([]store.AlertRule, len(body.Items))
	for i, item := range body.Items {
		rule := store.AlertRule{Item: item.Item, Enabled: item.Enabled, Threshold: item.Threshold,
			AfterS: item.AfterS, RemindS: item.RemindS}
		if !slices.ContainsFunc(current, func(c store.AlertRule) bool { return c.Item == rule.Item }) {
			writeError(w, http.StatusBadRequest, "item desconhecido neste servidor: "+rule.Item)
			return
		}
		if !alerts.HasThreshold(rule.Item) {
			rule.Threshold = 0
		}
		if err := alerts.Validate(rule); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		rules[i] = rule
	}
	if err := s.st.SetAlertRules(id, rules); err != nil {
		storeError(w, err)
		return
	}
	s.alertSettings(w, r, id)
}

func (s *server) testAlert(w http.ResponseWriter, r *http.Request, id int64) {
	var body struct {
		Item string `json:"item"`
	}
	if !readJSON(w, r, 4096, &body) {
		return
	}
	v, rules, err := s.serverRules(id)
	if err != nil {
		storeError(w, err)
		return
	}
	i := slices.IndexFunc(rules, func(c store.AlertRule) bool { return c.Item == body.Item })
	if i < 0 {
		writeError(w, http.StatusBadRequest, "item desconhecido neste servidor")
		return
	}
	if _, found, broken, err := s.loadTelegram(); err != nil || !found || broken {
		writeError(w, http.StatusConflict, "configure o Telegram antes, em Configurações")
		return
	}
	if !s.opts.Enqueue(alerts.TestMessage(v, rules[i], s.opts.Now(), s.opts.Location)) {
		writeError(w, http.StatusServiceUnavailable, "a fila de avisos não está disponível")
		return
	}
	w.WriteHeader(http.StatusAccepted)
}
