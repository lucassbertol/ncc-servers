package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"ncc/internal/secret"
	"ncc/internal/store"
	"ncc/internal/telegram"
)

const (
	telegramSetting = "telegram"
	telegramCalls   = 5 // per minute, for detection and tests
	testMessage     = "✅ Teste do Monitor de servidores: as mensagens estão chegando."
)

// telegramConfig is stored sealed: the token and the chat never stay in the
// database in the clear.
type telegramConfig struct {
	Token     string `json:"token"`
	ChatID    int64  `json:"chat_id"`
	ChatTitle string `json:"chat_title"`
	Bot       string `json:"bot"`
}

type callLimit struct {
	mu    sync.Mutex
	times []time.Time
}

func (l *callLimit) allow(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.times = slices.DeleteFunc(l.times, func(t time.Time) bool { return now.Sub(t) >= time.Minute })
	if len(l.times) >= telegramCalls {
		return false
	}
	l.times = append(l.times, now)
	return true
}

func (s *server) telegramRoutes() {
	route := func(pattern string, h http.HandlerFunc) {
		if pattern[:4] != "GET " {
			h = requireJSON(h)
		}
		s.mux.HandleFunc(pattern, s.requireSession(h))
	}
	route("GET /api/telegram", s.telegramStatus)
	route("PUT /api/telegram", s.telegramSave)
	route("DELETE /api/telegram", s.telegramRemove)
	route("POST /api/telegram/chats", s.telegramChats)
	route("POST /api/telegram/test", s.telegramTest)
}

var errNoTelegram = errors.New("o Telegram não está configurado")

// loadTelegram answers the stored configuration; broken means it exists but
// the current key cannot open it.
func (s *server) loadTelegram() (cfg telegramConfig, found, broken bool, err error) {
	return loadTelegramConfig(s.st, s.opts.Secrets)
}

func loadTelegramConfig(st *store.Store, box *secret.Box) (cfg telegramConfig, found, broken bool, err error) {
	value, found, err := st.Setting(telegramSetting)
	if err != nil || !found {
		return cfg, false, false, err
	}
	sealed, err := base64.StdEncoding.DecodeString(value)
	if err != nil || box == nil {
		return cfg, true, true, nil
	}
	plain, err := box.Open(sealed, []byte(telegramSetting))
	if err != nil || json.Unmarshal(plain, &cfg) != nil {
		return telegramConfig{}, true, true, nil
	}
	return cfg, true, false, nil
}

func (s *server) telegramStatus(w http.ResponseWriter, r *http.Request) {
	cfg, found, broken, err := s.loadTelegram()
	if err != nil {
		internalError(w, err)
		return
	}
	out := map[string]any{"available": s.opts.Secrets != nil, "configured": found && !broken, "broken": broken}
	if found && !broken {
		out["bot"], out["chat_id"], out["chat_title"] = cfg.Bot, strconv.FormatInt(cfg.ChatID, 10), cfg.ChatTitle
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) requireKey(w http.ResponseWriter) bool {
	if s.opts.Secrets == nil {
		writeError(w, http.StatusServiceUnavailable, "falta o arquivo de chave do painel; rode de novo o instalador do painel")
		return false
	}
	return true
}

func telegramError(w http.ResponseWriter, err error) {
	if errors.Is(err, telegram.ErrUnreachable) {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeError(w, http.StatusBadRequest, err.Error())
}

func (s *server) telegramContext(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), 25*time.Second)
}

// tokenFor uses the token typed now or, when it is empty, the stored one.
func (s *server) tokenFor(w http.ResponseWriter, typed string) (string, bool) {
	if typed == "" {
		cfg, found, broken, err := s.loadTelegram()
		if err != nil {
			internalError(w, err)
			return "", false
		}
		if !found || broken {
			writeError(w, http.StatusBadRequest, "informe o token do bot")
			return "", false
		}
		return cfg.Token, true
	}
	if !telegram.ValidToken(typed) {
		writeError(w, http.StatusBadRequest, "token em formato inválido; copie-o inteiro do @BotFather")
		return "", false
	}
	return typed, true
}

func (s *server) telegramSave(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token  string `json:"token"`
		ChatID string `json:"chat_id"`
	}
	if !s.requireKey(w) || !readJSON(w, r, 4096, &body) {
		return
	}
	token, ok := s.tokenFor(w, body.Token)
	if !ok {
		return
	}
	chatID, err := strconv.ParseInt(body.ChatID, 10, 64)
	if err != nil || chatID == 0 {
		writeError(w, http.StatusBadRequest, "ID do chat inválido; use \"Detectar chat\"")
		return
	}
	ctx, cancel := s.telegramContext(r)
	defer cancel()
	bot, err := s.opts.Telegram.GetMe(ctx, token)
	if err != nil {
		telegramError(w, err)
		return
	}
	chat, err := s.opts.Telegram.GetChat(ctx, token, chatID)
	if err != nil {
		if errors.Is(err, telegram.ErrUnreachable) {
			telegramError(w, err)
		} else {
			writeError(w, http.StatusBadRequest, "o bot não alcança esse chat; mande uma mensagem a ele ou adicione-o ao grupo")
		}
		return
	}
	plain, err := json.Marshal(telegramConfig{Token: token, ChatID: chatID, ChatTitle: chat.Title, Bot: bot.Username})
	if err != nil {
		internalError(w, err)
		return
	}
	sealed, err := s.opts.Secrets.Seal(plain, []byte(telegramSetting))
	if err == nil {
		err = s.st.SetSetting(telegramSetting, base64.StdEncoding.EncodeToString(sealed))
	}
	if err != nil {
		internalError(w, err)
		return
	}
	s.telegramStatus(w, r)
}

func (s *server) telegramRemove(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteSetting(telegramSetting); err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) telegramChats(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if !s.requireKey(w) || !readJSON(w, r, 4096, &body) {
		return
	}
	token, ok := s.tokenFor(w, body.Token)
	if !ok {
		return
	}
	if !s.calls.allow(s.opts.Now()) {
		writeError(w, http.StatusTooManyRequests, "aguarde um minuto antes de tentar de novo")
		return
	}
	ctx, cancel := s.telegramContext(r)
	defer cancel()
	chats, err := s.opts.Telegram.RecentChats(ctx, token)
	if err != nil {
		telegramError(w, err)
		return
	}
	out := make([]map[string]string, 0, len(chats))
	for i := len(chats) - 1; i >= 0; i-- { // newest first
		c := chats[i]
		out = append(out, map[string]string{"id": strconv.FormatInt(c.ID, 10), "title": c.Title, "type": c.Type})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) telegramTest(w http.ResponseWriter, r *http.Request) {
	cfg, found, broken, err := s.loadTelegram()
	if err != nil {
		internalError(w, err)
		return
	}
	if !found || broken {
		writeError(w, http.StatusConflict, errNoTelegram.Error())
		return
	}
	if !s.calls.allow(s.opts.Now()) {
		writeError(w, http.StatusTooManyRequests, "aguarde um minuto antes de tentar de novo")
		return
	}
	ctx, cancel := s.telegramContext(r)
	defer cancel()
	if err := s.opts.Telegram.Send(ctx, cfg.Token, cfg.ChatID, testMessage); err != nil {
		telegramError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// TelegramReady tells whether alerts can be sent.
func TelegramReady(st *store.Store, box *secret.Box) func() bool {
	return func() bool {
		_, found, broken, err := loadTelegramConfig(st, box)
		return err == nil && found && !broken
	}
}

// TelegramSender sends a message to the configured chat. It reads the
// configuration on every message, so a change applies at once.
func TelegramSender(st *store.Store, box *secret.Box, client *telegram.Client) func(context.Context, string) error {
	if client == nil {
		client = telegram.New()
	}
	return func(ctx context.Context, text string) error {
		cfg, found, broken, err := loadTelegramConfig(st, box)
		if err != nil {
			return err
		}
		if !found || broken {
			return errNoTelegram
		}
		return client.Send(ctx, cfg.Token, cfg.ChatID, text)
	}
}
