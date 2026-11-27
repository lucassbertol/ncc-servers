// Package collect reads the metrics of a Linux machine.
package collect

import (
	"bufio"
	"errors"
	"io"
	"strconv"
	"strings"
)

// CPUTimes are the accumulated jiffies of all cores.
type CPUTimes struct{ Total, Idle uint64 }

// ParseStat reads /proc/stat.
func ParseStat(r io.Reader) (t CPUTimes, cores int, err error) {
	found := false
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20) // the "intr" line is long on large machines
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 || !strings.HasPrefix(fields[0], "cpu") {
			continue
		}
		if fields[0] != "cpu" {
			cores++
			continue
		}
		if len(fields) < 9 {
			return CPUTimes{}, 0, errors.New("stat: short cpu line")
		}
		// user nice system idle iowait irq softirq steal; guest is already in user.
		for i, field := range fields[1:9] {
			v, err := strconv.ParseUint(field, 10, 64)
			if err != nil {
				return CPUTimes{}, 0, err
			}
			t.Total += v
			if i == 3 || i == 4 {
				t.Idle += v
			}
		}
		found = true
	}
	if err := sc.Err(); err != nil {
		return CPUTimes{}, 0, err
	}
	if !found {
		return CPUTimes{}, 0, errors.New("stat: no cpu line")
	}
	return t, cores, nil
}

// CPUPercent is the busy share between two readings. It reports false when the
// counters did not advance or went backwards.
func CPUPercent(prev, cur CPUTimes) (float64, bool) {
	if cur.Total <= prev.Total || cur.Idle < prev.Idle {
		return 0, false
	}
	total, idle := cur.Total-prev.Total, cur.Idle-prev.Idle
	if idle > total {
		return 0, false
	}
	return float64(total-idle) / float64(total) * 100, true
}
