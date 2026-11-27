package collect

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
	"syscall"
)

// Mount is a line of /proc/mounts.
type Mount struct{ Device, Point, FSType string }

// Only local disks. Network shares are left out: reading them can hang.
var diskTypes = map[string]bool{
	"ext2": true, "ext3": true, "ext4": true, "xfs": true, "btrfs": true, "zfs": true,
	"f2fs": true, "jfs": true, "reiserfs": true, "vfat": true, "exfat": true,
	"ntfs": true, "ntfs3": true, "fuseblk": true,
}

// ParseMounts returns the local disks, one mount point per device.
func ParseMounts(r io.Reader) ([]Mount, error) {
	var out []Mount
	seen := map[string]bool{}
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20) // overlay option lists are long
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 0 {
			continue
		}
		if len(fields) < 3 {
			return nil, fmt.Errorf("mounts: short line %q", sc.Text())
		}
		m := Mount{Device: unescape(fields[0]), Point: unescape(fields[1]), FSType: fields[2]}
		if !diskTypes[m.FSType] || seen[m.Device] {
			continue
		}
		seen[m.Device] = true
		out = append(out, m)
	}
	return out, sc.Err()
}

// unescape decodes the octal escapes of /proc/mounts, such as \040.
func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if v, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(v))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// statfs returns used and available bytes, matching the percentage of df.
func statfs(path string) (used, avail uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	size := uint64(st.Frsize)
	return (st.Blocks - st.Bfree) * size, st.Bavail * size, nil
}
