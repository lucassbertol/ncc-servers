package collect

import (
	"os"
	"strings"
	"testing"
)

func open(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestParseStat(t *testing.T) {
	got, cores, err := ParseStat(open(t, "stat"))
	if err != nil {
		t.Fatal(err)
	}
	// user..steal = 100+10+50+800+20+5+5+10; idle = 800+20
	if got != (CPUTimes{Total: 1000, Idle: 820}) || cores != 2 {
		t.Fatalf("got %+v cores %d", got, cores)
	}
}

func TestParseStatTruncated(t *testing.T) {
	for _, in := range []string{"", "cpu  1 2 3", "cpu  a b c d e f g h\n", "intr 1\n"} {
		if _, _, err := ParseStat(strings.NewReader(in)); err == nil {
			t.Errorf("%q: expected error", in)
		}
	}
}

func TestCPUPercent(t *testing.T) {
	prev := CPUTimes{1000, 800}
	if p, ok := CPUPercent(prev, CPUTimes{2000, 1550}); !ok || p != 25 {
		t.Fatalf("got %v %v, want 25", p, ok)
	}
	for name, cur := range map[string]CPUTimes{
		"equal":      prev,
		"total back": {900, 800},
		"idle back":  {2000, 700},
		"idle jumps": {1100, 950},
	} {
		if _, ok := CPUPercent(prev, cur); ok {
			t.Errorf("%s: expected false", name)
		}
	}
}
