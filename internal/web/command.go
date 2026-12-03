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

var errBadAddress = errors.New("endereço do painel inválido; configure --public-url com https://")

// BaseURL is the address the servers use to reach the panel: the configured
// one or the one the browser used.
func BaseURL(publicURL, host string) (string, error) {
	if publicURL == "" {
		if !hostPattern.MatchString(host) {
			return "", errBadAddress
		}
		return "https://" + host, nil
	}
	publicURL = strings.TrimSuffix(publicURL, "/")
	u, err := url.Parse(publicURL)
	if err != nil || u.Scheme != "https" || !hostPattern.MatchString(u.Host) || publicURL != "https://"+u.Host {
		return "", errBadAddress
	}
	return publicURL, nil
}

// The installer comes over a certificate no public authority signed (-k), but
// only the key of this panel is accepted (--pinnedpubkey).
func script(base, pin string) string {
	return "curl -fsSLk --pinnedpubkey '" + pin + "' " + base + "/install.sh | sudo sh"
}

// InstallCommand is what the administrator pastes on a new server.
func InstallCommand(base, pin, token string) string {
	return script(base, pin) + " -s -- --token " + token
}

// UpdateCommand updates the agent and keeps its code.
func UpdateCommand(base, pin string) string { return script(base, pin) }

// UninstallCommand removes the agent.
func UninstallCommand(base, pin string) string { return script(base, pin) + " -s -- --uninstall" }
