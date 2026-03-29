package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	input := `
default_tail = 200
format = "json"

[services.api]
source = "file"
log_path = "./logs/api.log"

[services.worker]
source = "docker-compose"
compose_file = "./docker-compose.yml"
container = "worker"
`
	cfg, err := Parse(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DefaultTail != 200 {
		t.Errorf("DefaultTail = %d, want 200", cfg.DefaultTail)
	}
	if cfg.Format != "json" {
		t.Errorf("Format = %q, want %q", cfg.Format, "json")
	}
	if len(cfg.Services) != 2 {
		t.Fatalf("len(Services) = %d, want 2", len(cfg.Services))
	}

	api := cfg.Services["api"]
	if api.Source != "file" {
		t.Errorf("api.Source = %q, want %q", api.Source, "file")
	}
	if api.LogPath != "./logs/api.log" {
		t.Errorf("api.LogPath = %q, want %q", api.LogPath, "./logs/api.log")
	}

	worker := cfg.Services["worker"]
	if worker.Source != "docker-compose" {
		t.Errorf("worker.Source = %q, want %q", worker.Source, "docker-compose")
	}
	if worker.ComposeFile != "./docker-compose.yml" {
		t.Errorf("worker.ComposeFile = %q, want %q", worker.ComposeFile, "./docker-compose.yml")
	}
	if worker.Container != "worker" {
		t.Errorf("worker.Container = %q, want %q", worker.Container, "worker")
	}
}

func TestParseDefaults(t *testing.T) {
	input := `
[services.app]
source = "file"
log_path = "./app.log"
`
	cfg, err := Parse(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DefaultTail != 500 {
		t.Errorf("DefaultTail = %d, want 500", cfg.DefaultTail)
	}
	if cfg.Format != "prefixed" {
		t.Errorf("Format = %q, want %q", cfg.Format, "prefixed")
	}
}

func TestParseServiceOrder(t *testing.T) {
	input := `
[services.charlie]
source = "file"
log_path = "./charlie.log"

[services.alpha]
source = "file"
log_path = "./alpha.log"

[services.bravo]
source = "file"
log_path = "./bravo.log"
`
	cfg, err := Parse(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"charlie", "alpha", "bravo"}
	if len(cfg.ServiceOrder) != len(want) {
		t.Fatalf("ServiceOrder length = %d, want %d", len(cfg.ServiceOrder), len(want))
	}
	for i, name := range want {
		if cfg.ServiceOrder[i] != name {
			t.Errorf("ServiceOrder[%d] = %q, want %q", i, cfg.ServiceOrder[i], name)
		}
	}
}

func TestResolvePaths(t *testing.T) {
	cfg := &Config{
		Services: map[string]ServiceConfig{
			"app": {
				Source:  "file",
				LogPath: "./logs/app.log",
			},
			"worker": {
				Source:      "docker-compose",
				ComposeFile: "./services/docker-compose.yml",
				Container:   "worker",
			},
		},
	}

	cfg.ResolvePaths("/home/user/project")

	app := cfg.Services["app"]
	wantLogPath := filepath.Join("/home/user/project", "logs/app.log")
	if app.LogPath != wantLogPath {
		t.Errorf("app.LogPath = %q, want %q", app.LogPath, wantLogPath)
	}

	worker := cfg.Services["worker"]
	wantCompose := filepath.Join("/home/user/project", "services/docker-compose.yml")
	if worker.ComposeFile != wantCompose {
		t.Errorf("worker.ComposeFile = %q, want %q", worker.ComposeFile, wantCompose)
	}
}

func TestParseValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr string
	}{
		{
			name:    "no services",
			input:   `default_tail = 100`,
			wantErr: "no services defined",
		},
		{
			name: "missing source",
			input: `
[services.app]
log_path = "./app.log"
`,
			wantErr: "missing source",
		},
		{
			name: "unknown source",
			input: `
[services.app]
source = "syslog"
`,
			wantErr: "unknown source",
		},
		{
			name: "file missing log_path",
			input: `
[services.app]
source = "file"
`,
			wantErr: "missing log_path",
		},
		{
			name: "docker-compose missing compose_file",
			input: `
[services.app]
source = "docker-compose"
container = "app"
`,
			wantErr: "missing compose_file",
		},
		{
			name: "docker-compose missing container",
			input: `
[services.app]
source = "docker-compose"
compose_file = "./docker-compose.yml"
`,
			wantErr: "missing container",
		},
		{
			name: "invalid format",
			input: `
format = "text"

[services.app]
source = "file"
log_path = "./app.log"
`,
			wantErr: "invalid format",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.input)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), tc.wantErr)
			}
		})
	}
}
