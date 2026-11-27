package collect

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"ncc/internal/proto"
)

// ParseMeminfo reads /proc/meminfo.
func ParseMeminfo(r io.Reader) (proto.Memory, error) {
	values := map[string]uint64{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		key, rest, ok := strings.Cut(sc.Text(), ":")
		fields := strings.Fields(rest)
		if !ok || len(fields) == 0 {
			continue
		}
		switch key {
		case "MemTotal", "MemAvailable", "SwapTotal", "SwapFree":
			v, err := strconv.ParseUint(fields[0], 10, 64)
			if err != nil {
				return proto.Memory{}, fmt.Errorf("meminfo %s: %w", key, err)
			}
			values[key] = v * 1024
		}
	}
	if err := sc.Err(); err != nil {
		return proto.Memory{}, err
	}
	total, hasTotal := values["MemTotal"]
	available, hasAvailable := values["MemAvailable"]
	swapTotal, swapFree := values["SwapTotal"], values["SwapFree"]
	if !hasTotal || !hasAvailable || available > total || swapFree > swapTotal {
		return proto.Memory{}, errors.New("meminfo: missing or inconsistent values")
	}
	return proto.Memory{
		Used: total - available, Total: total,
		SwapUsed: swapTotal - swapFree, SwapTotal: swapTotal,
	}, nil
}
