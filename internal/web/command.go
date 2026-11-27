package web

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// The address ends up in a script run with sudo, so only plain host names and
// addresses are accepted.
var hostPattern = regexp.MustCompile(`^([A-Za-z0-9.-]+|\[[0-9a-fA-F:]+\])(:[0-9]{1,5})?$`)

var errBadAddress = errors.New("endereço do painel inválido; configure --public-url")

// BaseURL is the address the servers use to reach the panel: the configured
// one or the one the browser used.
func BaseURL(publicURL, host string) (string, error) {
	if publicURL == "" {
		if !hostPattern.MatchString(host) {
			return "", errBadAddress
		}
		return "http://" + host, nil
	}
	publicURL = strings.TrimSuffix(publicURL, "/")
	u, err := url.Parse(publicURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || !hostPattern.MatchString(u.Host) ||
		publicURL != u.Scheme+"://"+u.Host {
		return "", errBadAddress
	}
	return publicURL, nil
}

// InstallCommand is what the administrator pastes on a server.
func InstallCommand(base, token string) string {
	return "curl -fsSL " + base + "/install.sh | sudo sh -s -- --token " + token
}
