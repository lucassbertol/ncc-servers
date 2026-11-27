package collect

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"ncc/internal/proto"
)

// NetCounters are the bytes an interface has received and sent.
type NetCounters struct{ Rx, Tx uint64 }

// ParseNetDev reads /proc/net/dev.
func ParseNetDev(r io.Reader) (map[string]NetCounters, error) {
	out := map[string]NetCounters{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		name, rest, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue // header lines
		}
		fields := strings.Fields(rest)
		if len(fields) < 9 {
			return nil, errors.New("net/dev: short line")
		}
		rx, errRx := strconv.ParseUint(fields[0], 10, 64)
		tx, errTx := strconv.ParseUint(fields[8], 10, 64)
		if err := errors.Join(errRx, errTx); err != nil {
			return nil, err
		}
		out[strings.TrimSpace(name)] = NetCounters{rx, tx}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, errors.New("net/dev: no interfaces")
	}
	return out, nil
}

var virtualPrefixes = []string{"veth", "docker", "br-", "virbr", "vnet", "cni",
	"flannel", "cali", "tun", "tap", "wg", "tailscale", "zt"}

// SelectInterfaces returns the physical interfaces or, when there is none,
// every interface that is not loopback, container or tunnel.
func SelectInterfaces(names []string, isPhysical func(string) bool) []string {
	var physical, other []string
	for _, name := range names {
		switch {
		case isPhysical(name):
			physical = append(physical, name)
		case name != "lo" && !hasAnyPrefix(name, virtualPrefixes):
			other = append(other, name)
		}
	}
	if len(physical) > 0 {
		return physical
	}
	return other
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// Rate is the traffic per second of the interfaces present in both readings. It
// reports false after a counter reset.
func Rate(prev, cur map[string]NetCounters, elapsed time.Duration) (proto.Net, bool) {
	if elapsed <= 0 {
		return proto.Net{}, false
	}
	var rx, tx uint64
	common := false
	for name, c := range cur {
		p, ok := prev[name]
		if !ok {
			continue
		}
		if c.Rx < p.Rx || c.Tx < p.Tx {
			return proto.Net{}, false
		}
		rx += c.Rx - p.Rx
		tx += c.Tx - p.Tx
		common = true
	}
	if !common {
		return proto.Net{}, false
	}
	s := elapsed.Seconds()
	return proto.Net{RxBps: float64(rx) / s, TxBps: float64(tx) / s}, true
}
