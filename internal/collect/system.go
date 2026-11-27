package collect

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// ParseOSRelease returns PRETTY_NAME of /etc/os-release.
func ParseOSRelease(r io.Reader) string {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "PRETTY_NAME="); ok {
			return strings.Trim(v, `"'`)
		}
	}
	return ""
}

func parseUptime(s string) (uint64, error) {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return 0, errors.New("uptime: empty")
	}
	v, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || v < 0 {
		return 0, errors.New("uptime: invalid")
	}
	return uint64(v), nil
}

// localIP is the address this machine uses to reach the panel. A UDP
// "connection" only picks a route; nothing is sent.
func localIP(panelURL string) (string, error) {
	u, err := url.Parse(panelURL)
	if err != nil || u.Hostname() == "" {
		return "", errors.New("ip: invalid panel address")
	}
	port := u.Port()
	if port == "" {
		port = "80"
	}
	conn, err := net.Dial("udp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	host, _, err := net.SplitHostPort(conn.LocalAddr().String())
	return host, err
}
