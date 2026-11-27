package collect

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"ncc/internal/proto"
)

func TestParseNetDev(t *testing.T) {
	got, err := ParseNetDev(open(t, "net_dev"))
	if err != nil {
		t.Fatal(err)
	}
	if got["eth0"] != (NetCounters{123456, 65432}) || got["docker0"] != (NetCounters{10, 20}) || len(got) != 3 {
		t.Fatalf("got %+v", got)
	}
	for _, in := range []string{"", "h1\nh2\n  eth0: 1 2 3", "h1\nh2\n eth0: a 0 0 0 0 0 0 0 b 0\n"} {
		if _, err := ParseNetDev(strings.NewReader(in)); err == nil {
			t.Errorf("%q: expected error", in)
		}
	}
}

func TestSelectInterfaces(t *testing.T) {
	physical := func(n string) bool { return n == "eth0" }
	got := SelectInterfaces([]string{"lo", "eth0", "docker0", "bond0"}, physical)
	if !reflect.DeepEqual(got, []string{"eth0"}) {
		t.Fatalf("physical: got %v", got)
	}
	none := func(string) bool { return false }
	got = SelectInterfaces([]string{"lo", "ens3", "veth1", "docker0", "br-ab", "virbr0", "vnet0",
		"cni0", "flannel.1", "cali1", "tun0", "tap0", "wg0", "tailscale0", "zt1"}, none)
	slices.Sort(got)
	if !reflect.DeepEqual(got, []string{"ens3"}) {
		t.Fatalf("virtual: got %v", got)
	}
}

func TestRate(t *testing.T) {
	prev := map[string]NetCounters{"eth0": {1000, 500}, "old": {1, 1}}
	cur := map[string]NetCounters{"eth0": {11000, 500}, "new": {999999, 999999}}
	got, ok := Rate(prev, cur, 10*time.Second)
	if !ok || got != (proto.Net{RxBps: 1000, TxBps: 0}) {
		t.Fatalf("got %+v %v", got, ok)
	}
	if _, ok := Rate(prev, map[string]NetCounters{"eth0": {10, 600}}, 10*time.Second); ok {
		t.Error("counter reset must return false")
	}
	if _, ok := Rate(prev, cur, 0); ok {
		t.Error("zero elapsed must return false")
	}
	if _, ok := Rate(prev, map[string]NetCounters{"new": {1, 1}}, time.Second); ok {
		t.Error("no common interface must return false")
	}
}
