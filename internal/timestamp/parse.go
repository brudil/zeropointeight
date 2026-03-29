package timestamp

import "time"

// formats defines each supported timestamp format alongside the exact number
// of characters that format occupies in a log line.
var formats = []struct {
	layout string
	length int
}{
	// ISO 8601 with millis and timezone, e.g. 2026-03-29T10:00:01.123Z
	{time.RFC3339Nano, 24},
	// ISO 8601 with millis and offset, e.g. 2026-03-29T10:00:01.123+05:30
	{time.RFC3339Nano, 29},
	// ISO 8601 with offset, e.g. 2026-03-29T10:00:01+05:30
	{time.RFC3339, 25},
	// ISO 8601 UTC without millis, e.g. 2026-03-29T10:00:01Z
	{time.RFC3339, 20},
	// Common log format, e.g. 29/Mar/2026:10:00:01 +0000
	{"02/Jan/2006:15:04:05 -0700", 26},
	// .NET default, e.g. 2026-03-29 10:00:01.123 +00:00
	{"2006-01-02 15:04:05.000 -07:00", 30},
	// Simple datetime, e.g. 2026-03-29 10:00:01
	{"2006-01-02 15:04:05", 19},
}

// ParseFromLine extracts a timestamp from the beginning of a log line.
// It tries multiple formats and returns the first match.
// Only the first 40 characters of the line are examined.
// Returns (zero, false) if no format matches.
func ParseFromLine(line string) (time.Time, bool) {
	const maxPrefix = 40
	if len(line) > maxPrefix {
		line = line[:maxPrefix]
	}

	for _, f := range formats {
		if len(line) < f.length {
			continue
		}
		t, err := time.Parse(f.layout, line[:f.length])
		if err == nil {
			return t, true
		}
	}

	return time.Time{}, false
}
