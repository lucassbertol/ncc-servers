package collect

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseMounts(t *testing.T) {
	got, err := ParseMounts(open(t, "root/proc/mounts"))
	if err != nil {
		t.Fatal(err)
	}
	want := []Mount{
		{Device: "/dev/sda1", Point: "/", FSType: "ext4"},
		{Device: "/dev/sdb1", Point: "/mnt/meu disco", FSType: "xfs"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if _, err := ParseMounts(strings.NewReader("/dev/sda1 /\n")); err == nil {
		t.Error("truncated line: expected error")
	}
}
