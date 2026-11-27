package collect

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseOSRelease(t *testing.T) {
	if got := ParseOSRelease(open(t, "root/etc/os-release")); got != "Debian GNU/Linux 13 (trixie)" {
		t.Fatalf("got %q", got)
	}
	if got := ParseOSRelease(strings.NewReader("ID=x\n")); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestParseUptime(t *testing.T) {
	if got, err := parseUptime("93784.22 180000.00\n"); err != nil || got != 93784 {
		t.Fatalf("got %v %v", got, err)
	}
	for _, in := range []string{"", "x", "-1 0"} {
		if _, err := parseUptime(in); err == nil {
			t.Errorf("%q: expected error", in)
		}
	}
}

func TestParseFailedUnits(t *testing.T) {
	in := "nginx.service loaded failed failed A web server\n  cron.service loaded failed failed Cron\n\n"
	got := ParseFailedUnits(strings.NewReader(in))
	if !reflect.DeepEqual(got, []string{"nginx.service", "cron.service"}) {
		t.Fatalf("got %v", got)
	}
	if got := ParseFailedUnits(strings.NewReader("")); got == nil || len(got) != 0 {
		t.Fatalf("empty must be a non-nil empty list, got %#v", got)
	}
}
