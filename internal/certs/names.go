package certs

import (
	"net"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
)

var dnsName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// LocalNames is how this machine can be reached: its addresses, its name and
// the configured public address.
func LocalNames(publicURL string) NameSet {
	n := NameSet{DNS: []string{"localhost"}, IPs: []net.IP{net.IPv4(127, 0, 0, 1).To4(), net.IPv6loopback}}
	addName := func(name string) {
		name = strings.ToLower(name)
		if ip := net.ParseIP(name); ip != nil {
			if !slices.ContainsFunc(n.IPs, ip.Equal) {
				n.IPs = append(n.IPs, ip)
			}
		} else if dnsName.MatchString(name) && !slices.Contains(n.DNS, name) {
			n.DNS = append(n.DNS, name)
		}
	}
	if host, err := os.Hostname(); err == nil && host != "" {
		addName(host)
		if !strings.Contains(host, ".") {
			addName(host + ".local")
			addName(host + ".lan")
		}
	}
	if u, err := url.Parse(publicURL); err == nil && u.Hostname() != "" {
		addName(u.Hostname())
	}
	addresses, _ := net.InterfaceAddrs()
	for _, a := range addresses {
		if network, ok := a.(*net.IPNet); ok && !network.IP.IsLoopback() && !network.IP.IsLinkLocalUnicast() {
			addName(network.IP.String())
		}
	}
	return n
}
