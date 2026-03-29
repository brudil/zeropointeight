package search

import (
	"context"
	"fmt"
	"regexp"
	"testing"
	"time"
)

type stubSource struct {
	lines []string
	err   error
}

func (s *stubSource) ReadLines(ctx context.Context, tail int, since *time.Duration) ([]string, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.lines, nil
}

func (s *stubSource) Follow(ctx context.Context, lines chan<- string) error {
	return nil
}

func TestSearch(t *testing.T) {
	services := []ServiceEntry{
		{
			Name: "api",
			Source: &stubSource{lines: []string{
				"INFO request started",
				"ERROR timeout on /users",
				"INFO request finished",
			}},
		},
		{
			Name: "worker",
			Source: &stubSource{lines: []string{
				"INFO processing job",
				"ERROR timeout on queue",
			}},
		},
	}

	pattern := regexp.MustCompile("ERROR")
	results, err := Run(context.Background(), services, pattern, Options{Tail: 500})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(results) != 2 {
		t.Fatalf("got %d results, want 2", len(results))
	}

	if len(results[0].Lines) != 1 {
		t.Fatalf("api lines = %d, want 1", len(results[0].Lines))
	}
	if results[0].Lines[0] != "ERROR timeout on /users" {
		t.Errorf("api line = %q, want %q", results[0].Lines[0], "ERROR timeout on /users")
	}

	if len(results[1].Lines) != 1 {
		t.Fatalf("worker lines = %d, want 1", len(results[1].Lines))
	}
}

func TestSearchNoMatches(t *testing.T) {
	services := []ServiceEntry{
		{
			Name:   "api",
			Source: &stubSource{lines: []string{"INFO all good"}},
		},
	}

	pattern := regexp.MustCompile("ERROR")
	results, err := Run(context.Background(), services, pattern, Options{Tail: 500})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(results[0].Lines) != 0 {
		t.Errorf("expected 0 lines, got %d", len(results[0].Lines))
	}
}

func TestSearchSourceError(t *testing.T) {
	services := []ServiceEntry{
		{
			Name:   "api",
			Source: &stubSource{err: fmt.Errorf("log file not found: /tmp/api.log")},
		},
		{
			Name:   "worker",
			Source: &stubSource{lines: []string{"ERROR something"}},
		},
	}

	pattern := regexp.MustCompile("ERROR")
	results, err := Run(context.Background(), services, pattern, Options{Tail: 500})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if results[0].Warning == "" {
		t.Error("expected warning for api service")
	}
	if len(results[0].Lines) != 0 {
		t.Errorf("expected 0 lines for failed source, got %d", len(results[0].Lines))
	}

	if len(results[1].Lines) != 1 {
		t.Errorf("worker lines = %d, want 1", len(results[1].Lines))
	}
}

func TestSearchNilPattern(t *testing.T) {
	services := []ServiceEntry{
		{
			Name: "api",
			Source: &stubSource{lines: []string{
				"line 1",
				"line 2",
			}},
		},
	}

	results, err := Run(context.Background(), services, nil, Options{Tail: 500})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(results[0].Lines) != 2 {
		t.Errorf("expected 2 lines (no filter), got %d", len(results[0].Lines))
	}
}
