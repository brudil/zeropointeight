package timestamp

import (
	"testing"
	"time"
)

func TestParseFromLine(t *testing.T) {
	tests := []struct {
		name string
		line string
		want time.Time
		ok   bool
	}{
		{
			name: "ISO 8601 UTC",
			line: "2026-03-29T10:00:01Z INFO some message",
			want: time.Date(2026, 3, 29, 10, 0, 1, 0, time.UTC),
			ok:   true,
		},
		{
			name: "ISO 8601 with millis",
			line: "2026-03-29T10:00:01.123Z INFO some message",
			want: time.Date(2026, 3, 29, 10, 0, 1, 123000000, time.UTC),
			ok:   true,
		},
		{
			name: "ISO 8601 with offset",
			line: "2026-03-29T10:00:01+05:30 INFO some message",
			want: time.Date(2026, 3, 29, 10, 0, 1, 0, time.FixedZone("", 5*3600+30*60)),
			ok:   true,
		},
		{
			name: "common log format",
			line: "29/Mar/2026:10:00:01 +0000 GET /index.html",
			want: time.Date(2026, 3, 29, 10, 0, 1, 0, time.UTC),
			ok:   true,
		},
		{
			name: "simple datetime",
			line: "2026-03-29 10:00:01 INFO some message",
			want: time.Date(2026, 3, 29, 10, 0, 1, 0, time.UTC),
			ok:   true,
		},
		{
			name: "dotnet default",
			line: "2026-03-29 10:00:01.123 +00:00 INFO some message",
			want: time.Date(2026, 3, 29, 10, 0, 1, 123000000, time.UTC),
			ok:   true,
		},
		{
			name: "no timestamp",
			line: "just some random log line with no timestamp",
			ok:   false,
		},
		{
			name: "empty line",
			line: "",
			ok:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseFromLine(tt.line)
			if ok != tt.ok {
				t.Fatalf("ok = %v, want %v", ok, tt.ok)
			}
			if !ok {
				return
			}
			if !got.Equal(tt.want) {
				t.Errorf("time = %v, want %v", got, tt.want)
			}
		})
	}
}
