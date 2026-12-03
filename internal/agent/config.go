// Package agent sends the samples of this machine to the panel.
package agent

import (
	"encoding/base64"
	"errors"
	"net/url"
	"strings"
)

// Config says where the panel is, which key it holds and who this server is.
type Config struct{ PanelURL, Pin, Token string }

const pinPrefix = "sha256//"

// LoadConfig reads NCC_PANEL_URL, NCC_PANEL_PIN and NCC_TOKEN.
func LoadConfig(getenv func(string) string) (Config, error) {
	c := Config{
		PanelURL: strings.TrimRight(getenv("NCC_PANEL_URL"), "/"),
		Pin:      getenv("NCC_PANEL_PIN"),
		Token:    getenv("NCC_TOKEN"),
	}
	u, err := url.Parse(c.PanelURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return Config{}, errors.New("NCC_PANEL_URL deve ser um endereço como https://192.168.0.10:8443")
	}
	encoded, ok := strings.CutPrefix(c.Pin, pinPrefix)
	if sum, err := base64.StdEncoding.DecodeString(encoded); !ok || err != nil || len(sum) != 32 {
		return Config{}, errors.New("NCC_PANEL_PIN ausente ou inválido; rode o comando de atualização mostrado no painel")
	}
	if c.Token == "" {
		return Config{}, errors.New("NCC_TOKEN não definido")
	}
	return c, nil
}
