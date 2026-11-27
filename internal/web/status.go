package web

import (
	"time"

	"ncc/internal/proto"
)

const offlineAfter = 3 * proto.Interval

// Status is "waiting", "online" or "offline".
func Status(lastSeen *time.Time, now time.Time) string {
	switch {
	case lastSeen == nil:
		return "waiting"
	case now.Sub(*lastSeen) >= offlineAfter:
		return "offline"
	default:
		return "online"
	}
}
