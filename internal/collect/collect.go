package collect

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ncc/internal/proto"
)

// Collector takes samples. CPU and network are rates, so they compare each
// reading with the previous one.
type Collector struct {
	Root        string // "/" in production
	Statfs      func(path string) (used, avail uint64, err error)
	FailedUnits func(ctx context.Context) ([]string, error)
	LocalIP     func() (string, error)
	Now         func() time.Time

	prevCPU *CPUTimes
	prevNet map[string]NetCounters
	prevAt  time.Time
}

// New returns a collector for this machine.
func New(panelURL string) *Collector {
	return &Collector{
		Root:        "/",
		Statfs:      statfs,
		FailedUnits: failedUnits,
		LocalIP:     func() (string, error) { return localIP(panelURL) },
		Now:         time.Now,
	}
}

func (c *Collector) path(name string) string { return filepath.Join(c.Root, name) }

func (c *Collector) read(name string, parse func(io.Reader) error) error {
	f, err := os.Open(c.path(name))
	if err != nil {
		return err
	}
	defer f.Close()
	if err := parse(f); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func (c *Collector) text(name string) (string, error) {
	data, err := os.ReadFile(c.path(name))
	return strings.TrimSpace(string(data)), err
}

// Collect takes one sample. A failed reading adds an error and leaves only its
// own field empty.
func (c *Collector) Collect(ctx context.Context) (proto.Sample, []error) {
	var s proto.Sample
	var errs []error
	check := func(err error) bool {
		if err != nil {
			errs = append(errs, err)
		}
		return err == nil
	}

	var cpu CPUTimes
	var cores int
	if check(c.read("proc/stat", func(r io.Reader) (err error) {
		cpu, cores, err = ParseStat(r)
		return err
	})) {
		if c.prevCPU != nil {
			if p, ok := CPUPercent(*c.prevCPU, cpu); ok {
				s.CPUPercent = &p
			}
		}
		c.prevCPU = &cpu
	} else {
		c.prevCPU = nil
	}

	load := proto.Load{Cores: cores}
	if check(c.read("proc/loadavg", func(r io.Reader) (err error) {
		load.Load1, load.Load5, load.Load15, err = ParseLoadavg(r)
		return err
	})) {
		s.Load = &load
	}

	var memory proto.Memory
	if check(c.read("proc/meminfo", func(r io.Reader) (err error) {
		memory, err = ParseMeminfo(r)
		return err
	})) {
		s.Memory = &memory
	}

	var mounts []Mount
	check(c.read("proc/mounts", func(r io.Reader) (err error) {
		mounts, err = ParseMounts(r)
		return err
	}))
	for _, m := range mounts {
		// A truncated name could collide with another, so long ones are skipped.
		if len(s.Disks) == proto.MaxDisks || len(m.Point) > proto.MaxStringLen ||
			!utf8.ValidString(m.Point) ||
			slices.ContainsFunc(s.Disks, func(d proto.Disk) bool { return d.Mount == m.Point }) {
			continue
		}
		used, avail, err := c.Statfs(c.path(m.Point))
		if err != nil {
			errs = append(errs, fmt.Errorf("disk %s: %w", m.Point, err))
			continue
		}
		s.Disks = append(s.Disks, proto.Disk{Mount: m.Point, Used: used, Total: used + avail})
	}

	var counters map[string]NetCounters
	if check(c.read("proc/net/dev", func(r io.Reader) (err error) {
		counters, err = ParseNetDev(r)
		return err
	})) {
		names := make([]string, 0, len(counters))
		for name := range counters {
			names = append(names, name)
		}
		selected := map[string]NetCounters{}
		for _, name := range SelectInterfaces(names, c.isPhysical) {
			selected[name] = counters[name]
		}
		now := c.Now()
		if c.prevNet != nil {
			if rate, ok := Rate(c.prevNet, selected, now.Sub(c.prevAt)); ok {
				s.Net = &rate
			}
		}
		c.prevNet, c.prevAt = selected, now
	} else {
		c.prevNet = nil
	}

	s.System = c.system(check)

	if units, err := c.FailedUnits(ctx); check(err) {
		units = units[:min(len(units), proto.MaxServices)]
		clipped := make([]string, len(units))
		for i, u := range units {
			clipped[i] = clip(u)
		}
		s.FailedServices = &clipped
	}
	return s, errs
}

func (c *Collector) isPhysical(name string) bool {
	_, err := os.Stat(c.path(filepath.Join("sys/class/net", name, "device")))
	return err == nil
}

func (c *Collector) system(check func(error) bool) *proto.System {
	var y proto.System
	if v, err := c.text("proc/sys/kernel/hostname"); check(err) {
		y.Hostname = clip(v)
	}
	if v, err := c.text("proc/sys/kernel/osrelease"); check(err) {
		y.Kernel = clip(v)
	}
	check(c.read("etc/os-release", func(r io.Reader) error {
		y.Distro = clip(ParseOSRelease(r))
		return nil
	}))
	if v, err := c.text("proc/uptime"); check(err) {
		up, err := parseUptime(v)
		if check(err) {
			y.UptimeSeconds = up
		}
	}
	if ip, err := c.LocalIP(); check(err) {
		y.IP = clip(ip)
	}
	return &y
}

// clip keeps a text within the protocol limit without splitting a character.
func clip(s string) string {
	s = strings.ToValidUTF8(s, "?")
	if len(s) <= proto.MaxStringLen {
		return s
	}
	n := proto.MaxStringLen
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
