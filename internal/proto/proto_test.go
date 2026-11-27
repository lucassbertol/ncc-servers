package proto

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func f(v float64) *float64 { return &v }

func full() Sample {
	failed := []string{"nginx.service"}
	return Sample{
		CPUPercent:     f(12.5),
		Load:           &Load{Load1: 0.5, Load5: 0.4, Load15: 0.3, Cores: 4},
		Memory:         &Memory{Used: 1, Total: 2, SwapUsed: 0, SwapTotal: 0},
		Disks:          []Disk{{Mount: "/", Used: 5, Total: 10}},
		Net:            &Net{RxBps: 100, TxBps: 0},
		System:         &System{Hostname: "web-01", IP: "10.0.0.2", Distro: "Debian", Kernel: "6.1", UptimeSeconds: 10},
		FailedServices: &failed,
	}
}

func TestValidate(t *testing.T) {
	long := strings.Repeat("a", 257)
	many := func(n int) []Disk {
		d := make([]Disk, n)
		for i := range d {
			d[i] = Disk{Mount: fmt.Sprintf("/m%d", i), Total: 1}
		}
		return d
	}
	services := func(n int) *[]string {
		s := make([]string, n)
		for i := range s {
			s[i] = "x.service"
		}
		return &s
	}
	cases := []struct {
		name   string
		mutate func(*Sample)
		ok     bool
	}{
		{"complete", func(*Sample) {}, true},
		{"empty", func(s *Sample) { *s = Sample{} }, true},
		{"64 disks", func(s *Sample) { s.Disks = many(64) }, true},
		{"cpu negative", func(s *Sample) { s.CPUPercent = f(-1) }, false},
		{"cpu over 100", func(s *Sample) { s.CPUPercent = f(101) }, false},
		{"cpu NaN", func(s *Sample) { s.CPUPercent = f(math.NaN()) }, false},
		{"load negative", func(s *Sample) { s.Load.Load1 = -1 }, false},
		{"cores negative", func(s *Sample) { s.Load.Cores = -1 }, false},
		{"memory used > total", func(s *Sample) { s.Memory.Used = 3 }, false},
		{"swap used > total", func(s *Sample) { s.Memory.SwapUsed = 1 }, false},
		{"disk used > total", func(s *Sample) { s.Disks[0].Used = 11 }, false},
		{"net negative", func(s *Sample) { s.Net.RxBps = -1 }, false},
		{"net infinite", func(s *Sample) { s.Net.TxBps = math.Inf(1) }, false},
		{"65 disks", func(s *Sample) { s.Disks = many(65) }, false},
		{"201 services", func(s *Sample) { s.FailedServices = services(201) }, false},
		{"long hostname", func(s *Sample) { s.System.Hostname = long }, false},
		{"long service", func(s *Sample) { s.FailedServices = &[]string{long} }, false},
		{"long mount", func(s *Sample) { s.Disks[0].Mount = "/" + long }, false},
		{"empty mount", func(s *Sample) { s.Disks[0].Mount = "" }, false},
		{"repeated mount", func(s *Sample) { s.Disks = append(s.Disks, s.Disks[0]) }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := full()
			c.mutate(&s)
			if err := s.Validate(); (err == nil) != c.ok {
				t.Fatalf("Validate() = %v, want ok=%v", err, c.ok)
			}
		})
	}
}
