// Package agent sends the samples of this machine to the panel.
package agent

import (
	"errors"
	"net/url"
	"strings"
)

type Config struct{ PanelURL, Token string }

// LoadConfig reads NCC_PANEL_URL and NCC_TOKEN.
func LoadConfig(getenv func(string) string) (Config, error) {
	c := Config{
		PanelURL: strings.TrimRight(getenv("NCC_PANEL_URL"), "/"),
		Token:    getenv("NCC_TOKEN"),
	}
	u, err := url.Parse(c.PanelURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Config{}, errors.New("NCC_PANEL_URL deve ser um endereço como http://192.168.0.10:8080")
	}
	if c.Token == "" {
		return Config{}, errors.New("NCC_TOKEN não definido")
	}
	return c, nil
}
