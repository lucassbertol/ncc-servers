package collect

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeRoot copies testdata/root so a test can change the counters.
func fakeRoot(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/root")); err != nil && !errors.Is(err, fs.ErrExist) {
		t.Fatal(err)
	}
	return dir
}

func write(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testCollector(root string) *Collector {
	now := time.Unix(1000, 0)
	return &Collector{
		Root:        root,
		Statfs:      func(string) (uint64, uint64, error) { return 60, 40, nil },
		FailedUnits: func(context.Context) ([]string, error) { return []string{}, nil },
		LocalIP:     func() (string, error) { return "10.0.0.2", nil },
		Now: func() time.Time {
			now = now.Add(10 * time.Second)
			return now
		},
	}
}

func TestCollectTwice(t *testing.T) {
	root := fakeRoot(t)
	c := testCollector(root)
	first, errs := c.Collect(context.Background())
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if first.CPUPercent != nil || first.Net != nil {
		t.Fatal("first reading has no CPU or network rate")
	}
	write(t, root, "proc/stat", "cpu  350 10 50 1550 20 5 5 10 0 0\ncpu0 1\ncpu1 1\n")
	write(t, root, "proc/net/dev", "h\nh\n eth0: 133456 0 0 0 0 0 0 0 65432 0\n")
	s, errs := c.Collect(context.Background())
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	if s.CPUPercent == nil || *s.CPUPercent != 25 {
		t.Errorf("cpu = %v", s.CPUPercent)
	}
	if s.Net == nil || s.Net.RxBps != 1000 || s.Net.TxBps != 0 {
		t.Errorf("net = %+v", s.Net)
	}
	if s.Load == nil || s.Load.Cores != 2 || s.Load.Load1 != 0.52 {
		t.Errorf("load = %+v", s.Load)
	}
	if len(s.Disks) != 2 || s.Disks[0].Used != 60 || s.Disks[0].Total != 100 {
		t.Errorf("disks = %+v", s.Disks)
	}
	y := s.System
	if y == nil || y.Hostname != "web-01" || y.Kernel != "6.12.0-amd64" || y.IP != "10.0.0.2" ||
		y.UptimeSeconds != 93784 || y.Distro != "Debian GNU/Linux 13 (trixie)" {
		t.Errorf("system = %+v", y)
	}
}

func TestCollectPartialFailure(t *testing.T) {
	c := testCollector(fakeRoot(t))
	c.Statfs = func(p string) (uint64, uint64, error) {
		if strings.HasSuffix(p, "meu disco") {
			return 0, 0, errors.New("boom")
		}
		return 1, 1, nil
	}
	c.FailedUnits = func(context.Context) ([]string, error) { return nil, errors.New("no systemd") }
	c.Collect(context.Background())
	s, errs := c.Collect(context.Background())
	if len(errs) != 2 {
		t.Fatalf("errors = %v", errs)
	}
	if len(s.Disks) != 1 || s.Disks[0].Mount != "/" || s.Memory == nil || s.Load == nil || s.FailedServices != nil {
		t.Fatalf("sample = %+v", s)
	}
}

func TestCollectCounterReset(t *testing.T) {
	root := fakeRoot(t)
	c := testCollector(root)
	c.Collect(context.Background())
	write(t, root, "proc/stat", "cpu  1 0 0 1 0 0 0 0\ncpu0 1\n")
	write(t, root, "proc/net/dev", "h\nh\n eth0: 1 0 0 0 0 0 0 0 1 0\n")
	s, errs := c.Collect(context.Background())
	if s.CPUPercent != nil || s.Net != nil || len(errs) != 0 {
		t.Fatalf("cpu %v net %+v errs %v", s.CPUPercent, s.Net, errs)
	}
}

func TestNoFailedServices(t *testing.T) {
	s, _ := testCollector(fakeRoot(t)).Collect(context.Background())
	if s.FailedServices == nil || *s.FailedServices == nil || len(*s.FailedServices) != 0 {
		t.Fatalf("got %#v", s.FailedServices)
	}
}

func TestCollectRespectsLimits(t *testing.T) {
	root := fakeRoot(t)
	var mounts strings.Builder
	for i := range 80 {
		fmt.Fprintf(&mounts, "/dev/d%d /m%d ext4 rw 0 0\n", i, i)
	}
	fmt.Fprintf(&mounts, "/dev/long /%s ext4 rw 0 0\n", strings.Repeat("x", 300))
	write(t, root, "proc/mounts", mounts.String())
	write(t, root, "etc/os-release", "PRETTY_NAME=\""+strings.Repeat("é", 300)+"\"\n")
	c := testCollector(root)
	c.FailedUnits = func(context.Context) ([]string, error) {
		units := make([]string, 300)
		for i := range units {
			units[i] = strings.Repeat("s", 300)
		}
		return units, nil
	}
	s, _ := c.Collect(context.Background())
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
}
