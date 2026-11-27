package collect

import (
	"errors"
	"io"
	"strconv"
	"strings"
)

// ParseLoadavg reads /proc/loadavg.
func ParseLoadavg(r io.Reader) (l1, l5, l15 float64, err error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return 0, 0, 0, err
	}
	fields := strings.Fields(string(data))
	if len(fields) < 3 {
		return 0, 0, 0, errors.New("loadavg: short line")
	}
	var v [3]float64
	for i := range v {
		if v[i], err = strconv.ParseFloat(fields[i], 64); err != nil {
			return 0, 0, 0, err
		}
	}
	return v[0], v[1], v[2], nil
}
