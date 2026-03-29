package output

import (
	"bytes"
	"regexp"
	"testing"

	"github.com/brudil/zeropointeight/internal/search"
)

func TestPrefixedFormatter(t *testing.T) {
	results := []search.ServiceResult{
		{
			Name:  "api",
			Lines: []string{"INFO request started", "ERROR timeout"},
		},
		{
			Name:  "worker",
			Lines: []string{"INFO processing job"},
		},
	}

	var buf bytes.Buffer
	f := NewPrefixedFormatter(nil, false)
	f.Format(&buf, results)

	got := buf.String()

	// Check padding — "worker" is longer (6) than "api" (3), so prefix width = len("[worker]") = 8
	// "[api]   " and "[worker]" should both be padded to same width
	want := "[api]    INFO request started\n[api]    ERROR timeout\n[worker] INFO processing job\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestPrefixedFormatterWarning(t *testing.T) {
	results := []search.ServiceResult{
		{
			Name:    "api",
			Warning: "log file not found: /tmp/api.log",
		},
		{
			Name:  "worker",
			Lines: []string{"INFO ok"},
		},
	}

	var buf bytes.Buffer
	f := NewPrefixedFormatter(nil, false)
	f.Format(&buf, results)

	got := buf.String()
	want := "[api]    WARN: log file not found: /tmp/api.log\n[worker] INFO ok\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestPrefixedFormatterEmpty(t *testing.T) {
	results := []search.ServiceResult{
		{
			Name:  "api",
			Lines: []string{},
		},
	}

	var buf bytes.Buffer
	f := NewPrefixedFormatter(nil, false)
	f.Format(&buf, results)

	if buf.Len() != 0 {
		t.Errorf("expected empty output, got %q", buf.String())
	}
}

func TestPrefixedFormatterColorDisabled(t *testing.T) {
	results := []search.ServiceResult{
		{
			Name:  "api",
			Lines: []string{"ERROR timeout", "WARN slow", "INFO ok"},
		},
	}

	var buf bytes.Buffer
	f := NewPrefixedFormatter(regexp.MustCompile("timeout"), true)
	f.Format(&buf, results)

	got := buf.String()
	want := "[api] ERROR timeout\n[api] WARN slow\n[api] INFO ok\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestJSONFormatter(t *testing.T) {
	results := []search.ServiceResult{
		{
			Name:  "api",
			Lines: []string{"INFO request started", "ERROR timeout"},
		},
		{
			Name:  "worker",
			Lines: []string{"INFO processing job"},
		},
	}

	var buf bytes.Buffer
	f := &JSONFormatter{}
	f.Format(&buf, results)

	got := buf.String()
	want := `{"service":"api","line":"INFO request started"}
{"service":"api","line":"ERROR timeout"}
{"service":"worker","line":"INFO processing job"}
`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestJSONFormatterWarning(t *testing.T) {
	results := []search.ServiceResult{
		{
			Name:    "api",
			Warning: "file not found",
		},
	}

	var buf bytes.Buffer
	f := &JSONFormatter{}
	f.Format(&buf, results)

	got := buf.String()
	want := `{"service":"api","warning":"file not found"}
`
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
