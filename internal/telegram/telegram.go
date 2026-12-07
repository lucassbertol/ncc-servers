// Package telegram talks to the Bot API of Telegram.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func New() *Client {
	return &Client{BaseURL: "https://api.telegram.org", HTTP: &http.Client{Timeout: 10 * time.Second}}
}

var tokenPattern = regexp.MustCompile(`^[0-9]{3,20}:[A-Za-z0-9_-]{30,64}$`)

// ValidToken checks the shape of a token from @BotFather.
func ValidToken(token string) bool { return tokenPattern.MatchString(token) }

type Bot struct{ Username, Name string }

type Chat struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

// RetryAfter means Telegram asked to wait before sending again.
type RetryAfter struct{ Wait time.Duration }

func (e *RetryAfter) Error() string { return fmt.Sprintf("o Telegram pediu para aguardar %s", e.Wait) }

// ErrUnreachable means Telegram could not be reached.
var ErrUnreachable = errors.New("sem acesso ao Telegram; confira se esta máquina acessa a internet")

// call posts to a method. The address carries the token, so errors never
// include it.
func (c *Client) call(ctx context.Context, token, method string, params, result any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/bot"+token+"/"+method, bytes.NewReader(body))
	if err != nil {
		return errors.New("token inválido")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) && u.Timeout() {
			return fmt.Errorf("%w (tempo esgotado)", ErrUnreachable)
		}
		return ErrUnreachable
	}
	defer resp.Body.Close()
	var answer struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
		Parameters  struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&answer); err != nil {
		// A proxy or an outage of Telegram answers without its JSON.
		return fmt.Errorf("%w (o Telegram respondeu %s)", ErrUnreachable, resp.Status)
	}
	if !answer.OK {
		if resp.StatusCode == http.StatusTooManyRequests {
			return &RetryAfter{Wait: time.Duration(max(answer.Parameters.RetryAfter, 1)) * time.Second}
		}
		description := strings.ReplaceAll(answer.Description, token, "…")
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusNotFound {
			return errors.New("o Telegram recusou o token")
		}
		return fmt.Errorf("o Telegram recusou: %s", description)
	}
	if result != nil {
		return json.Unmarshal(answer.Result, result)
	}
	return nil
}

func (c *Client) GetMe(ctx context.Context, token string) (Bot, error) {
	var r struct {
		Username  string `json:"username"`
		FirstName string `json:"first_name"`
	}
	err := c.call(ctx, token, "getMe", struct{}{}, &r)
	return Bot{Username: r.Username, Name: r.FirstName}, err
}

type rawChat struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Title     string `json:"title"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

func (r rawChat) chat() Chat {
	title := r.Title
	if title == "" {
		title = strings.TrimSpace(r.FirstName + " " + r.LastName)
	}
	if title == "" {
		title = r.Username
	}
	return Chat{ID: r.ID, Title: title, Type: r.Type}
}

// GetChat confirms that the bot can reach the chat, and gives its name.
func (c *Client) GetChat(ctx context.Context, token string, chatID int64) (Chat, error) {
	var r rawChat
	err := c.call(ctx, token, "getChat", map[string]any{"chat_id": chatID}, &r)
	return r.chat(), err
}

// RecentChats lists the chats that wrote to the bot recently, newest last.
func (c *Client) RecentChats(ctx context.Context, token string) ([]Chat, error) {
	type holder struct {
		Chat rawChat `json:"chat"`
	}
	var updates []struct {
		Message       *holder `json:"message"`
		EditedMessage *holder `json:"edited_message"`
		ChannelPost   *holder `json:"channel_post"`
		MyChatMember  *holder `json:"my_chat_member"`
	}
	if err := c.call(ctx, token, "getUpdates", map[string]any{"limit": 100}, &updates); err != nil {
		return nil, err
	}
	var out []Chat
	for _, u := range updates {
		for _, h := range []*holder{u.Message, u.EditedMessage, u.ChannelPost, u.MyChatMember} {
			if h == nil || h.Chat.ID == 0 {
				continue
			}
			out = slices.DeleteFunc(out, func(c Chat) bool { return c.ID == h.Chat.ID })
			out = append(out, h.Chat.chat())
		}
	}
	return out, nil
}

func (c *Client) Send(ctx context.Context, token string, chatID int64, text string) error {
	return c.call(ctx, token, "sendMessage", map[string]any{"chat_id": chatID, "text": text}, nil)
}
