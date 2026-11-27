// Package proto defines the sample the agent sends to the panel.
package proto

import (
	"errors"
	"fmt"
	"math"
	"time"
)

const (
	Interval     = 10 * time.Second
	MaxBodyBytes = 64 << 10
	MaxDisks     = 64
	MaxServices  = 200
	MaxStringLen = 256
)

// Sample is one reading of a server. A nil field was not collected.
type Sample struct {
	CPUPercent *float64 `json:"cpu_percent,omitempty"`
	Load       *Load    `json:"load,omitempty"`
	Memory     *Memory  `json:"memory,omitempty"`
	Disks      []Disk   `json:"disks,omitempty"`
	Net        *Net     `json:"net,omitempty"`
	System     *System  `json:"system,omitempty"`
	// FailedServices is empty when no service has failed.
	FailedServices *[]string `json:"failed_services,omitempty"`
}

type Load struct {
	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`
	Cores  int     `json:"cores"`
}

// Memory values are in bytes.
type Memory struct {
	Used      uint64 `json:"used"`
	Total     uint64 `json:"total"`
	SwapUsed  uint64 `json:"swap_used"`
	SwapTotal uint64 `json:"swap_total"`
}

// Disk values are in bytes.
type Disk struct {
	Mount string `json:"mount"`
	Used  uint64 `json:"used"`
	Total uint64 `json:"total"`
}

type Net struct {
	RxBps float64 `json:"rx_bps"`
	TxBps float64 `json:"tx_bps"`
}

type System struct {
	Hostname      string `json:"hostname"`
	IP            string `json:"ip"`
	Distro        string `json:"distro"`
	Kernel        string `json:"kernel"`
	UptimeSeconds uint64 `json:"uptime_seconds"`
}

func finiteNonNegative(values ...float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return false
		}
	}
	return true
}

// Validate rejects values that a well-behaved agent never sends.
func (s *Sample) Validate() error {
	if p := s.CPUPercent; p != nil && (!finiteNonNegative(*p) || *p > 100) {
		return errors.New("cpu_percent out of range")
	}
	if l := s.Load; l != nil && (!finiteNonNegative(l.Load1, l.Load5, l.Load15) || l.Cores < 0) {
		return errors.New("invalid load")
	}
	if m := s.Memory; m != nil && (m.Used > m.Total || m.SwapUsed > m.SwapTotal) {
		return errors.New("memory used exceeds total")
	}
	if len(s.Disks) > MaxDisks {
		return errors.New("too many disks")
	}
	mounts := make(map[string]bool, len(s.Disks))
	for _, d := range s.Disks {
		if d.Mount == "" || len(d.Mount) > MaxStringLen || mounts[d.Mount] {
			return errors.New("invalid or repeated mount point")
		}
		mounts[d.Mount] = true
		if d.Used > d.Total {
			return fmt.Errorf("disk %q: used exceeds total", d.Mount)
		}
	}
	if n := s.Net; n != nil && !finiteNonNegative(n.RxBps, n.TxBps) {
		return errors.New("invalid network rate")
	}
	var texts []string
	if y := s.System; y != nil {
		texts = append(texts, y.Hostname, y.IP, y.Distro, y.Kernel)
	}
	if f := s.FailedServices; f != nil {
		if len(*f) > MaxServices {
			return errors.New("too many services")
		}
		texts = append(texts, *f...)
	}
	for _, t := range texts {
		if len(t) > MaxStringLen {
			return errors.New("text too long")
		}
	}
	return nil
}
