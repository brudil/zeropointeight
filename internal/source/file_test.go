package source

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFileSourceFollow(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "app.log")

	// Create initial file
	if err := os.WriteFile(logPath, []byte("existing line\n"), 0644); err != nil {
		t.Fatal(err)
	}

	src := NewFileSource(logPath)
	lines := make(chan string, 10)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Start following in a goroutine
	errCh := make(chan error, 1)
	go func() {
		errCh <- src.Follow(ctx, lines)
	}()

	// Give the watcher time to start
	time.Sleep(100 * time.Millisecond)

	// Append new lines to the file
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(f, "new line 1")
	fmt.Fprintln(f, "new line 2")
	f.Close()

	// Read lines with timeout
	var got []string
	timeout := time.After(1 * time.Second)
	for {
		select {
		case line := <-lines:
			got = append(got, line)
			if len(got) >= 2 {
				cancel()
				goto done
			}
		case <-timeout:
			cancel()
			goto done
		}
	}
done:

	if len(got) < 2 {
		t.Fatalf("got %d lines, want at least 2", len(got))
	}
	if got[0] != "new line 1" {
		t.Errorf("got[0] = %q, want %q", got[0], "new line 1")
	}
	if got[1] != "new line 2" {
		t.Errorf("got[1] = %q, want %q", got[1], "new line 2")
	}
}

func TestFileSourceReadLines(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "app.log")

	lines := []string{
		"line 1",
		"line 2",
		"line 3",
		"line 4",
		"line 5",
	}
	if err := os.WriteFile(logPath, []byte(strings.Join(lines, "\n")+"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	src := NewFileSource(logPath)
	got, err := src.ReadLines(context.Background(), 3, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{"line 3", "line 4", "line 5"}
	if len(got) != len(want) {
		t.Fatalf("got %d lines, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestFileSourceReadLinesAllLines(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "app.log")

	if err := os.WriteFile(logPath, []byte("line 1\nline 2\n"), 0644); err != nil {
		t.Fatal(err)
	}

	src := NewFileSource(logPath)
	got, err := src.ReadLines(context.Background(), 500, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(got) != 2 {
		t.Fatalf("got %d lines, want 2", len(got))
	}
}

func TestFileSourceReadLinesMissingFile(t *testing.T) {
	src := NewFileSource("/nonexistent/path/app.log")
	_, err := src.ReadLines(context.Background(), 500, nil)
	if err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestFileSourceReadLinesSince(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "app.log")

	now := time.Now().UTC()
	old := now.Add(-10 * time.Minute)
	recent := now.Add(-2 * time.Minute)

	content := fmt.Sprintf("%s INFO old message\n%s INFO recent message\n",
		old.Format(time.RFC3339),
		recent.Format(time.RFC3339),
	)
	if err := os.WriteFile(logPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	src := NewFileSource(logPath)
	since := 5 * time.Minute
	got, err := src.ReadLines(context.Background(), 500, &since)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("got %d lines, want 1", len(got))
	}
	if !strings.Contains(got[0], "recent message") {
		t.Errorf("got %q, want line containing 'recent message'", got[0])
	}
}

func TestFileSourceReadLinesSinceNoTimestamp(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "app.log")

	if err := os.WriteFile(logPath, []byte("no timestamp here\n"), 0644); err != nil {
		t.Fatal(err)
	}

	src := NewFileSource(logPath)
	since := 5 * time.Minute
	got, err := src.ReadLines(context.Background(), 500, &since)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Lines without timestamps should be included (fail-open)
	if len(got) != 1 {
		t.Fatalf("got %d lines, want 1 (fail-open for unparseable timestamps)", len(got))
	}
}
