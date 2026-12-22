package history

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var ago = regexp.MustCompile(`^(\d+)\s*(h|d|w)$`)

// ParseSince reads a moment given as a date (2026-12-01) or as a time ago in
// hours, days or weeks (48h, 7d, 2w). An empty string gives the zero time.
func ParseSince(s string, now time.Time) (time.Time, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return time.Time{}, nil
	}
	if m := ago.FindStringSubmatch(s); m != nil {
		n, err := strconv.Atoi(m[1])
		if err == nil && n < 100_000 {
			unit := map[string]time.Duration{"h": time.Hour, "d": 24 * time.Hour, "w": 7 * 24 * time.Hour}[m[2]]
			return now.Add(-time.Duration(n) * unit), nil
		}
	}
	if t, err := time.ParseInLocation(time.DateOnly, s, now.Location()); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("can't read %q as a time; use a date like 2026-12-01, or 48h, 7d or 2w", s)
}
