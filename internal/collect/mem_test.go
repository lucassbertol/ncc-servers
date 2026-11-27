package collect

import (
	"strings"
	"testing"

	"ncc/internal/proto"
)

func TestParseMeminfo(t *testing.T) {
	got, err := ParseMeminfo(open(t, "meminfo"))
	if err != nil {
		t.Fatal(err)
	}
	want := proto.Memory{Used: 12000 * 1024, Total: 16000 * 1024}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseMeminfoSwap(t *testing.T) {
	got, err := ParseMeminfo(strings.NewReader("MemTotal: 10 kB\nMemAvailable: 10 kB\nSwapTotal: 8 kB\nSwapFree: 6 kB\n"))
	if err != nil || got.SwapUsed != 2*1024 || got.SwapTotal != 8*1024 || got.Used != 0 {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestParseMeminfoInvalid(t *testing.T) {
	for _, in := range []string{
		"",
		"MemTotal: 10 kB\n",
		"MemTotal: 10 kB\nMemAvailable:",
		"MemTotal: x kB\nMemAvailable: 1 kB\n",
		"MemTotal: 1 kB\nMemAvailable: 2 kB\n",
	} {
		if _, err := ParseMeminfo(strings.NewReader(in)); err == nil {
			t.Errorf("%q: expected error", in)
		}
	}
}
