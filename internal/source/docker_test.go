package source

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestDockerSourceReadLines(t *testing.T) {
	var capturedArgs []string
	src := &DockerComposeSource{
		ComposeFile: "/path/to/docker-compose.yml",
		Container:   "api",
		Exec: func(ctx context.Context, name string, args ...string) (string, error) {
			capturedArgs = append([]string{name}, args...)
			return "line 1\nline 2\nline 3\n", nil
		},
	}

	got, err := src.ReadLines(context.Background(), 100, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify command
	wantArgs := []string{
		"docker", "compose", "-f", "/path/to/docker-compose.yml",
		"logs", "api", "--no-log-prefix", "--tail", "100",
	}
	if len(capturedArgs) != len(wantArgs) {
		t.Fatalf("args = %v, want %v", capturedArgs, wantArgs)
	}
	for i := range wantArgs {
		if capturedArgs[i] != wantArgs[i] {
			t.Errorf("args[%d] = %q, want %q", i, capturedArgs[i], wantArgs[i])
		}
	}

	// Verify output
	if len(got) != 3 {
		t.Fatalf("got %d lines, want 3", len(got))
	}
	if got[0] != "line 1" {
		t.Errorf("got[0] = %q, want %q", got[0], "line 1")
	}
}

func TestDockerSourceReadLinesSince(t *testing.T) {
	var capturedArgs []string
	src := &DockerComposeSource{
		ComposeFile: "/path/to/docker-compose.yml",
		Container:   "api",
		Exec: func(ctx context.Context, name string, args ...string) (string, error) {
			capturedArgs = append([]string{name}, args...)
			return "line 1\n", nil
		},
	}

	since := 5 * time.Minute
	_, err := src.ReadLines(context.Background(), 100, &since)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should include --since flag
	argsStr := strings.Join(capturedArgs, " ")
	if !strings.Contains(argsStr, "--since 5m0s") {
		t.Errorf("args = %v, expected --since flag", capturedArgs)
	}
}

func TestDockerSourceExecError(t *testing.T) {
	src := &DockerComposeSource{
		ComposeFile: "/path/to/docker-compose.yml",
		Container:   "api",
		Exec: func(ctx context.Context, name string, args ...string) (string, error) {
			return "", fmt.Errorf("container not running")
		},
	}

	_, err := src.ReadLines(context.Background(), 100, nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
