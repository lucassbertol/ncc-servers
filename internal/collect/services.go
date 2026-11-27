package collect

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// ParseFailedUnits returns the first column of systemctl list-units.
func ParseFailedUnits(r io.Reader) []string {
	units := []string{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		if fields := strings.Fields(sc.Text()); len(fields) > 0 {
			units = append(units, fields[0])
		}
	}
	return units
}

func failedUnits(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", "list-units", "--type=service",
		"--state=failed", "--no-legend", "--plain", "--no-pager").Output()
	if err != nil {
		return nil, fmt.Errorf("systemctl: %w", err)
	}
	return ParseFailedUnits(bytes.NewReader(out)), nil
}
