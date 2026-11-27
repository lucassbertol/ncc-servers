package collect

import (
	"strings"
	"testing"
)

func TestParseLoadavg(t *testing.T) {
	a, b, c, err := ParseLoadavg(open(t, "loadavg"))
	if err != nil || a != 0.52 || b != 0.41 || c != 0.30 {
		t.Fatalf("got %v %v %v %v", a, b, c, err)
	}
	for _, in := range []string{"", "0.1 0.2", "a b c"} {
		if _, _, _, err := ParseLoadavg(strings.NewReader(in)); err == nil {
			t.Errorf("%q: expected error", in)
		}
	}
}
