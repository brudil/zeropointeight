# zeropointeight Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build `zpe`, a CLI tool that searches across multiple local service logs (files and docker compose containers) and returns unified, service-prefixed results.

**Architecture:** Config-driven service registry (`zpe.toml`) with a Source interface abstraction over file and docker-compose log backends. A search layer applies regex matching across sources, and output formatters render results in prefixed or JSON format. Cobra handles CLI parsing.

**Tech Stack:** Go 1.23+, github.com/spf13/cobra (CLI), github.com/BurntSushi/toml (config), github.com/fatih/color (colour), github.com/fsnotify/fsnotify (file watching)

---

## File Structure

```
.gitignore                              — Go build artifacts, editor files, binaries
go.mod                                  — Module declaration and dependencies
cmd/zpe/main.go                         — CLI entry point, cobra commands, flag wiring
internal/config/config.go               — Config types, TOML parsing, validation, path resolution
internal/config/config_test.go          — Config parsing and resolution tests
internal/config/walk.go                 — Directory walk to find zpe.toml
internal/config/walk_test.go            — Walk tests with temp directories
internal/source/source.go              — Source interface definition
internal/source/file.go                — File source: ReadLines and Follow
internal/source/file_test.go           — File source tests with temp files
internal/source/docker.go              — Docker compose source: ReadLines and Follow
internal/source/docker_test.go         — Docker compose source tests (mocked exec)
internal/search/search.go              — Search orchestration: iterate sources, apply regex, collect results
internal/search/search_test.go         — Search tests
internal/output/formatter.go           — Formatter interface, prefixed and JSON implementations
internal/output/formatter_test.go      — Formatter tests
internal/timestamp/parse.go            — Multi-format timestamp parser
internal/timestamp/parse_test.go       — Timestamp parsing tests
```

---

### Task 1: Project Scaffold

**Files:**
- Create: `.gitignore`
- Create: `go.mod`
- Create: `cmd/zpe/main.go`

- [ ] **Step 1: Create .gitignore**

```gitignore
# Binaries
zpe
*.exe
*.exe~
*.dll
*.so
*.dylib

# Test binary
*.test

# Output
*.out

# Go workspace
go.work
go.work.sum

# IDE
.idea/
.vscode/
*.swp
*.swo
*~
```

- [ ] **Step 2: Create go.mod**

```
go mod init github.com/brudil/zeropointeight
```

Run: `cd /Users/brudil/Projects/zeropointeight && go mod init github.com/brudil/zeropointeight`

- [ ] **Step 3: Create minimal main.go**

```go
package main

import "fmt"

var version = "dev"

func main() {
	fmt.Printf("zpe %s\n", version)
}
```

- [ ] **Step 4: Verify it builds and runs**

Run: `cd /Users/brudil/Projects/zeropointeight && go build -o zpe ./cmd/zpe && ./zpe`
Expected: `zpe dev`

- [ ] **Step 5: Clean up binary and commit**

```bash
rm -f zpe
git add .gitignore go.mod cmd/zpe/main.go
git commit -m "feat: project scaffold with minimal main"
```

---

### Task 2: Config Types, TOML Parsing & Validation

**Files:**
- Create: `internal/config/config.go`
- Create: `internal/config/config_test.go`

- [ ] **Step 1: Write failing test for basic config parsing**

```go
package config

import (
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
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/config/ -run TestParse -v`
Expected: compilation error — `Parse` not defined

- [ ] **Step 3: Install toml dependency and implement config types and parsing**

Run: `cd /Users/brudil/Projects/zeropointeight && go get github.com/BurntSushi/toml`

Then create `internal/config/config.go`:

```go
package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

type Config struct {
	DefaultTail  int                      `toml:"default_tail"`
	Format       string                   `toml:"format"`
	Services     map[string]ServiceConfig `toml:"services"`
	ServiceOrder []string
}

type ServiceConfig struct {
	Source      string `toml:"source"`
	LogPath     string `toml:"log_path"`
	ComposeFile string `toml:"compose_file"`
	Container   string `toml:"container"`
}

func Parse(data string) (*Config, error) {
	var cfg Config
	meta, err := toml.Decode(data, &cfg)
	if err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	for _, key := range meta.Keys() {
		if len(key) == 2 && key[0] == "services" {
			cfg.ServiceOrder = append(cfg.ServiceOrder, key[1])
		}
	}

	if cfg.DefaultTail == 0 {
		cfg.DefaultTail = 500
	}
	if cfg.Format == "" {
		cfg.Format = "prefixed"
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}
	return Parse(string(data))
}

func (c *Config) ResolvePaths(configRoot string) {
	for name, svc := range c.Services {
		if svc.LogPath != "" {
			svc.LogPath = filepath.Join(configRoot, svc.LogPath)
		}
		if svc.ComposeFile != "" {
			svc.ComposeFile = filepath.Join(configRoot, svc.ComposeFile)
		}
		c.Services[name] = svc
	}
}

func (c *Config) validate() error {
	if len(c.Services) == 0 {
		return fmt.Errorf("config: no services defined")
	}

	if c.Format != "prefixed" && c.Format != "json" {
		return fmt.Errorf("config: invalid format %q, must be \"prefixed\" or \"json\"", c.Format)
	}

	for name, svc := range c.Services {
		if svc.Source == "" {
			return fmt.Errorf("config: service %q missing source", name)
		}
		switch svc.Source {
		case "file":
			if svc.LogPath == "" {
				return fmt.Errorf("config: service %q (file) missing log_path", name)
			}
		case "docker-compose":
			if svc.ComposeFile == "" {
				return fmt.Errorf("config: service %q (docker-compose) missing compose_file", name)
			}
			if svc.Container == "" {
				return fmt.Errorf("config: service %q (docker-compose) missing container", name)
			}
		default:
			return fmt.Errorf("config: service %q has unknown source %q", name, svc.Source)
		}
	}

	return nil
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/config/ -run TestParse -v`
Expected: PASS

- [ ] **Step 5: Write test for defaults**

Add to `internal/config/config_test.go`:

```go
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
```

- [ ] **Step 6: Run test to verify it passes**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/config/ -run TestParseDefaults -v`
Expected: PASS

- [ ] **Step 7: Write test for service order preservation**

Add to `internal/config/config_test.go`:

```go
func TestParseServiceOrder(t *testing.T) {
	input := `
[services.charlie]
source = "file"
log_path = "./c.log"

[services.alpha]
source = "file"
log_path = "./a.log"

[services.bravo]
source = "file"
log_path = "./b.log"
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
```

- [ ] **Step 8: Run test to verify it passes**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/config/ -run TestParseServiceOrder -v`
Expected: PASS

- [ ] **Step 9: Write tests for validation errors**

Add to `internal/config/config_test.go`:

```go
func TestParseValidationErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "no services",
			input: `default_tail = 100`,
			want:  "no services defined",
		},
		{
			name: "missing source",
			input: `
[services.app]
log_path = "./app.log"
`,
			want: "missing source",
		},
		{
			name: "unknown source",
			input: `
[services.app]
source = "magic"
`,
			want: "unknown source",
		},
		{
			name: "file missing log_path",
			input: `
[services.app]
source = "file"
`,
			want: "missing log_path",
		},
		{
			name: "docker-compose missing compose_file",
			input: `
[services.app]
source = "docker-compose"
container = "web"
`,
			want: "missing compose_file",
		},
		{
			name: "docker-compose missing container",
			input: `
[services.app]
source = "docker-compose"
compose_file = "./docker-compose.yml"
`,
			want: "missing container",
		},
		{
			name: "invalid format",
			input: `
format = "xml"
[services.app]
source = "file"
log_path = "./app.log"
`,
			want: "invalid format",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse(tt.input)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if got := err.Error(); !contains(got, tt.want) {
				t.Errorf("error = %q, want it to contain %q", got, tt.want)
			}
		})
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
```

- [ ] **Step 10: Run all config tests**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/config/ -v`
Expected: all PASS

- [ ] **Step 11: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go go.mod go.sum
git commit -m "feat: config types, TOML parsing, validation, and path resolution"
```

---

### Task 3: Config Walk & Path Resolution

**Files:**
- Create: `internal/config/walk.go`
- Create: `internal/config/walk_test.go`
- Modify: `internal/config/config_test.go`

- [ ] **Step 1: Write failing test for finding zpe.toml in current directory**

```go
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindInCurrentDir(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "zpe.toml")
	if err := os.WriteFile(configPath, []byte("[services.a]\nsource = \"file\"\nlog_path = \"./a.log\"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	got, err := Find(dir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != configPath {
		t.Errorf("Find() = %q, want %q", got, configPath)
	}
}

func TestFindInParentDir(t *testing.T) {
	root := t.TempDir()
	configPath := filepath.Join(root, "zpe.toml")
	if err := os.WriteFile(configPath, []byte("[services.a]\nsource = \"file\"\nlog_path = \"./a.log\"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	nested := filepath.Join(root, "a", "b", "c")
	if err := os.MkdirAll(nested, 0755); err != nil {
		t.Fatal(err)
	}

	got, err := Find(nested)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != configPath {
		t.Errorf("Find() = %q, want %q", got, configPath)
	}
}

func TestFindNotFound(t *testing.T) {
	dir := t.TempDir()
	_, err := Find(dir)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/config/ -run TestFind -v`
Expected: compilation error — `Find` not defined

- [ ] **Step 3: Implement config walk**

Create `internal/config/walk.go`:

```go
package config

import (
	"fmt"
	"os"
	"path/filepath"
)

const ConfigFileName = "zpe.toml"

func Find(startDir string) (string, error) {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", err
	}
	origDir := dir

	for {
		candidate := filepath.Join(dir, ConfigFileName)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s found (searched from %s to /)", ConfigFileName, origDir)
		}
		dir = parent
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/config/ -run TestFind -v`
Expected: all PASS

- [ ] **Step 5: Write test for path resolution**

Add to `internal/config/config_test.go`:

```go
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
```

- [ ] **Step 6: Run test to verify it passes**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/config/ -run TestResolvePaths -v`
Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add internal/config/walk.go internal/config/walk_test.go internal/config/config_test.go
git commit -m "feat: config directory walk and path resolution"
```

---

### Task 4: Source Interface & File Source ReadLines

**Files:**
- Create: `internal/source/source.go`
- Create: `internal/source/file.go`
- Create: `internal/source/file_test.go`

- [ ] **Step 1: Define Source interface**

Create `internal/source/source.go`:

```go
package source

import (
	"context"
	"time"
)

type Source interface {
	ReadLines(ctx context.Context, tail int, since *time.Duration) ([]string, error)
	Follow(ctx context.Context, lines chan<- string) error
}
```

- [ ] **Step 2: Write failing test for FileSource ReadLines**

Create `internal/source/file_test.go`:

```go
package source

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
```

- [ ] **Step 3: Run tests to verify they fail**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/source/ -run TestFileSource -v`
Expected: compilation error — `NewFileSource` not defined

- [ ] **Step 4: Implement FileSource ReadLines**

Create `internal/source/file.go`:

```go
package source

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"time"
)

type FileSource struct {
	Path string
}

func NewFileSource(path string) *FileSource {
	return &FileSource{Path: path}
}

func (f *FileSource) ReadLines(ctx context.Context, tail int, since *time.Duration) ([]string, error) {
	file, err := os.Open(f.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("log file not found: %s", f.Path)
		}
		return nil, err
	}
	defer file.Close()

	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	if len(lines) > tail {
		lines = lines[len(lines)-tail:]
	}

	return lines, nil
}

func (f *FileSource) Follow(ctx context.Context, lines chan<- string) error {
	return fmt.Errorf("Follow not implemented")
}
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/source/ -run TestFileSource -v`
Expected: all PASS

- [ ] **Step 6: Commit**

```bash
git add internal/source/source.go internal/source/file.go internal/source/file_test.go
git commit -m "feat: source interface and file source ReadLines"
```

---

### Task 5: Timestamp Parsing

**Files:**
- Create: `internal/timestamp/parse.go`
- Create: `internal/timestamp/parse_test.go`

- [ ] **Step 1: Write failing tests for all timestamp formats**

Create `internal/timestamp/parse_test.go`:

```go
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
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/timestamp/ -v`
Expected: compilation error — `ParseFromLine` not defined

- [ ] **Step 3: Implement timestamp parser**

Create `internal/timestamp/parse.go`:

```go
package timestamp

import (
	"time"
)

var formats = []string{
	time.RFC3339Nano,                 // 2026-03-29T10:00:01.123Z or with offset
	time.RFC3339,                     // 2026-03-29T10:00:01Z or with offset
	"02/Jan/2006:15:04:05 -0700",     // common log format
	"2006-01-02 15:04:05.000 -07:00", // dotnet default
	"2006-01-02 15:04:05",            // simple datetime
}

const maxPrefixLen = 40

func ParseFromLine(line string) (time.Time, bool) {
	if len(line) == 0 {
		return time.Time{}, false
	}

	prefix := line
	if len(prefix) > maxPrefixLen {
		prefix = prefix[:maxPrefixLen]
	}

	for _, format := range formats {
		t, err := time.Parse(format, prefix[:min(len(prefix), len(format)+5)])
		if err == nil {
			return t, true
		}
		// Try parsing just the format length
		if len(prefix) >= len(format) {
			t, err = time.Parse(format, prefix[:len(format)])
			if err == nil {
				return t, true
			}
		}
	}

	// Try each format against progressively shorter prefixes
	for end := min(len(prefix), maxPrefixLen); end >= 19; end-- {
		for _, format := range formats {
			t, err := time.Parse(format, prefix[:end])
			if err == nil {
				return t, true
			}
		}
	}

	return time.Time{}, false
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/timestamp/ -v`
Expected: all PASS. If any format fails, adjust the parsing logic and re-run.

- [ ] **Step 5: Commit**

```bash
git add internal/timestamp/parse.go internal/timestamp/parse_test.go
git commit -m "feat: multi-format timestamp parser for log lines"
```

---

### Task 6: File Source --since Filtering

**Files:**
- Modify: `internal/source/file.go`
- Modify: `internal/source/file_test.go`

- [ ] **Step 1: Write failing test for --since filtering**

Add to `internal/source/file_test.go`:

```go
func TestFileSourceReadLinesSince(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "app.log")

	// Write lines with timestamps: some old, some recent
	// Use fixed times relative to "now" by writing timestamps directly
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
```

Add these imports at the top of the test file: `"fmt"`, `"time"`, `"strings"`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/source/ -run TestFileSourceReadLinesSince -v`
Expected: FAIL — current implementation ignores `since` parameter

- [ ] **Step 3: Implement --since filtering in FileSource**

Update `internal/source/file.go` — replace the `ReadLines` method:

```go
package source

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"time"

	"github.com/brudil/zeropointeight/internal/timestamp"
)

type FileSource struct {
	Path string
}

func NewFileSource(path string) *FileSource {
	return &FileSource{Path: path}
}

func (f *FileSource) ReadLines(ctx context.Context, tail int, since *time.Duration) ([]string, error) {
	file, err := os.Open(f.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("log file not found: %s", f.Path)
		}
		return nil, err
	}
	defer file.Close()

	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	if len(lines) > tail {
		lines = lines[len(lines)-tail:]
	}

	if since != nil {
		cutoff := time.Now().Add(-*since)
		var filtered []string
		for _, line := range lines {
			ts, ok := timestamp.ParseFromLine(line)
			if !ok {
				// Fail-open: include lines without parseable timestamps
				filtered = append(filtered, line)
				continue
			}
			if ts.After(cutoff) || ts.Equal(cutoff) {
				filtered = append(filtered, line)
			}
		}
		lines = filtered
	}

	return lines, nil
}

func (f *FileSource) Follow(ctx context.Context, lines chan<- string) error {
	return fmt.Errorf("Follow not implemented")
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/source/ -v`
Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add internal/source/file.go internal/source/file_test.go
git commit -m "feat: file source --since filtering with timestamp parsing"
```

---

### Task 7: Docker Compose Source ReadLines

**Files:**
- Create: `internal/source/docker.go`
- Create: `internal/source/docker_test.go`

- [ ] **Step 1: Write failing test for docker compose command construction**

Create `internal/source/docker_test.go`:

```go
package source

import (
	"context"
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
```

Add `"fmt"` to imports.

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/source/ -run TestDockerSource -v`
Expected: compilation error — `DockerComposeSource` not defined

- [ ] **Step 3: Implement DockerComposeSource**

Create `internal/source/docker.go`:

```go
package source

import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

type ExecFunc func(ctx context.Context, name string, args ...string) (string, error)

type DockerComposeSource struct {
	ComposeFile string
	Container   string
	Exec        ExecFunc
}

func NewDockerComposeSource(composeFile, container string) *DockerComposeSource {
	return &DockerComposeSource{
		ComposeFile: composeFile,
		Container:   container,
		Exec:        defaultExec,
	}
}

func defaultExec(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (d *DockerComposeSource) ReadLines(ctx context.Context, tail int, since *time.Duration) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	args := []string{
		"compose", "-f", d.ComposeFile,
		"logs", d.Container, "--no-log-prefix",
		"--tail", strconv.Itoa(tail),
	}
	if since != nil {
		args = append(args, "--since", since.String())
	}

	output, err := d.Exec(ctx, "docker", args...)
	if err != nil {
		return nil, fmt.Errorf("docker compose logs: %w", err)
	}

	var lines []string
	scanner := bufio.NewScanner(strings.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		if line != "" {
			lines = append(lines, line)
		}
	}

	return lines, nil
}

func (d *DockerComposeSource) Follow(ctx context.Context, lines chan<- string) error {
	return fmt.Errorf("Follow not implemented")
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/source/ -run TestDockerSource -v`
Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add internal/source/docker.go internal/source/docker_test.go
git commit -m "feat: docker compose source with mocked exec"
```

---

### Task 8: Search (Regex Matching & Orchestration)

**Files:**
- Create: `internal/search/search.go`
- Create: `internal/search/search_test.go`

- [ ] **Step 1: Write failing test for search orchestration**

Create `internal/search/search_test.go`:

```go
package search

import (
	"context"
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

	// First service should have a warning, no lines
	if results[0].Warning == "" {
		t.Error("expected warning for api service")
	}
	if len(results[0].Lines) != 0 {
		t.Errorf("expected 0 lines for failed source, got %d", len(results[0].Lines))
	}

	// Second service should have results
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

	// nil pattern = return all lines (used in follow mode without filter)
	results, err := Run(context.Background(), services, nil, Options{Tail: 500})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(results[0].Lines) != 2 {
		t.Errorf("expected 2 lines (no filter), got %d", len(results[0].Lines))
	}
}
```

Add `"fmt"` to imports.

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/search/ -v`
Expected: compilation error — types not defined

- [ ] **Step 3: Implement search orchestration**

Create `internal/search/search.go`:

```go
package search

import (
	"context"
	"regexp"
	"time"

	"github.com/brudil/zeropointeight/internal/source"
)

type ServiceEntry struct {
	Name   string
	Source source.Source
}

type Options struct {
	Tail  int
	Since *time.Duration
}

type ServiceResult struct {
	Name    string
	Lines   []string
	Warning string
}

func Run(ctx context.Context, services []ServiceEntry, pattern *regexp.Regexp, opts Options) ([]ServiceResult, error) {
	var results []ServiceResult

	for _, svc := range services {
		lines, err := svc.Source.ReadLines(ctx, opts.Tail, opts.Since)
		if err != nil {
			results = append(results, ServiceResult{
				Name:    svc.Name,
				Warning: err.Error(),
			})
			continue
		}

		var matched []string
		for _, line := range lines {
			if pattern == nil || pattern.MatchString(line) {
				matched = append(matched, line)
			}
		}

		results = append(results, ServiceResult{
			Name:  svc.Name,
			Lines: matched,
		})
	}

	return results, nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/search/ -v`
Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add internal/search/search.go internal/search/search_test.go
git commit -m "feat: search orchestration with regex matching across sources"
```

---

### Task 9: Prefixed Output Formatter

**Files:**
- Create: `internal/output/formatter.go`
- Create: `internal/output/formatter_test.go`

- [ ] **Step 1: Write failing test for prefixed formatter**

Create `internal/output/formatter_test.go`:

```go
package output

import (
	"bytes"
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
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/output/ -v`
Expected: compilation error — `NewPrefixedFormatter` not defined

- [ ] **Step 3: Implement prefixed formatter**

Create `internal/output/formatter.go`:

```go
package output

import (
	"fmt"
	"io"
	"regexp"

	"github.com/brudil/zeropointeight/internal/search"
)

type Formatter interface {
	Format(w io.Writer, results []search.ServiceResult)
}

type PrefixedFormatter struct {
	Pattern *regexp.Regexp
	NoColor bool
}

func NewPrefixedFormatter(pattern *regexp.Regexp, noColor bool) *PrefixedFormatter {
	return &PrefixedFormatter{
		Pattern: pattern,
		NoColor: noColor,
	}
}

func (f *PrefixedFormatter) Format(w io.Writer, results []search.ServiceResult) {
	maxLen := 0
	for _, r := range results {
		nameLen := len(r.Name) + 2 // brackets: [name]
		if nameLen > maxLen {
			maxLen = nameLen
		}
	}

	for _, r := range results {
		prefix := fmt.Sprintf("[%s]", r.Name)

		if r.Warning != "" {
			fmt.Fprintf(w, "%-*s WARN: %s\n", maxLen, prefix, r.Warning)
			continue
		}

		for _, line := range r.Lines {
			fmt.Fprintf(w, "%-*s %s\n", maxLen, prefix, line)
		}
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/output/ -v`
Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add internal/output/formatter.go internal/output/formatter_test.go
git commit -m "feat: prefixed output formatter with aligned service name padding"
```

---

### Task 10: JSON Output Formatter

**Files:**
- Modify: `internal/output/formatter.go`
- Modify: `internal/output/formatter_test.go`

- [ ] **Step 1: Write failing test for JSON formatter**

Add to `internal/output/formatter_test.go`:

```go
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
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/output/ -run TestJSON -v`
Expected: compilation error — `JSONFormatter` not defined

- [ ] **Step 3: Implement JSON formatter**

Add to `internal/output/formatter.go`:

```go
import (
	"encoding/json"
	// ... existing imports
)

type JSONFormatter struct{}

type jsonLine struct {
	Service string `json:"service"`
	Line    string `json:"line,omitempty"`
	Warning string `json:"warning,omitempty"`
}

func (f *JSONFormatter) Format(w io.Writer, results []search.ServiceResult) {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)

	for _, r := range results {
		if r.Warning != "" {
			enc.Encode(jsonLine{Service: r.Name, Warning: r.Warning})
			continue
		}
		for _, line := range r.Lines {
			enc.Encode(jsonLine{Service: r.Name, Line: line})
		}
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/output/ -v`
Expected: all PASS

- [ ] **Step 5: Commit**

```bash
git add internal/output/formatter.go internal/output/formatter_test.go
git commit -m "feat: JSON (JSONL) output formatter"
```

---

### Task 11: Colour Support

**Files:**
- Modify: `internal/output/formatter.go`
- Modify: `internal/output/formatter_test.go`

- [ ] **Step 1: Install colour dependency**

Run: `cd /Users/brudil/Projects/zeropointeight && go get github.com/fatih/color`

- [ ] **Step 2: Write test for colour formatting rules**

Add to `internal/output/formatter_test.go`:

```go
func TestPrefixedFormatterColorDisabled(t *testing.T) {
	// When NoColor is true, output should be plain text (same as existing tests)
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
	// With NoColor=true, output should be plain
	want := "[api] ERROR timeout\n[api] WARN slow\n[api] INFO ok\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
```

Add `"regexp"` to imports.

- [ ] **Step 3: Run test to verify it passes** (should already pass with existing implementation since NoColor=true)

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/output/ -run TestPrefixedFormatterColor -v`
Expected: PASS

- [ ] **Step 4: Implement colour in prefixed formatter**

Update the `Format` method in `internal/output/formatter.go` to add colour support:

```go
import (
	"github.com/fatih/color"
	// ... existing imports
)

func (f *PrefixedFormatter) Format(w io.Writer, results []search.ServiceResult) {
	maxLen := 0
	for _, r := range results {
		nameLen := len(r.Name) + 2
		if nameLen > maxLen {
			maxLen = nameLen
		}
	}

	useColor := !f.NoColor

	dimColor := color.New(color.Faint)
	errorColor := color.New(color.FgRed)
	warnColor := color.New(color.FgYellow)
	boldColor := color.New(color.Bold)

	for _, r := range results {
		prefix := fmt.Sprintf("[%s]", r.Name)
		paddedPrefix := fmt.Sprintf("%-*s", maxLen, prefix)

		if r.Warning != "" {
			if useColor {
				fmt.Fprintf(w, "%s %s\n", dimColor.Sprint(paddedPrefix), warnColor.Sprintf("WARN: %s", r.Warning))
			} else {
				fmt.Fprintf(w, "%s WARN: %s\n", paddedPrefix, r.Warning)
			}
			continue
		}

		for _, line := range r.Lines {
			displayLine := line

			if useColor && f.Pattern != nil {
				displayLine = f.Pattern.ReplaceAllStringFunc(displayLine, func(match string) string {
					return boldColor.Sprint(match)
				})
			}

			if useColor {
				coloredPrefix := dimColor.Sprint(paddedPrefix)
				if isError(line) {
					fmt.Fprintf(w, "%s %s\n", coloredPrefix, errorColor.Sprint(displayLine))
				} else if isWarn(line) {
					fmt.Fprintf(w, "%s %s\n", coloredPrefix, warnColor.Sprint(displayLine))
				} else {
					fmt.Fprintf(w, "%s %s\n", coloredPrefix, displayLine)
				}
			} else {
				fmt.Fprintf(w, "%s %s\n", paddedPrefix, line)
			}
		}
	}
}

func isError(line string) bool {
	return containsWord(line, "ERROR") || containsWord(line, "FATAL")
}

func isWarn(line string) bool {
	return containsWord(line, "WARN")
}

func containsWord(s, word string) bool {
	for i := 0; i <= len(s)-len(word); i++ {
		if s[i:i+len(word)] == word {
			return true
		}
	}
	return false
}
```

- [ ] **Step 5: Run all output tests to verify nothing is broken**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/output/ -v`
Expected: all PASS

- [ ] **Step 6: Commit**

```bash
git add internal/output/formatter.go internal/output/formatter_test.go go.mod go.sum
git commit -m "feat: colour support for prefixed output (error=red, warn=yellow, match=bold)"
```

---

### Task 12: CLI Root Command & Search Flow

**Files:**
- Modify: `cmd/zpe/main.go`

- [ ] **Step 1: Install cobra dependency**

Run: `cd /Users/brudil/Projects/zeropointeight && go get github.com/spf13/cobra`

- [ ] **Step 2: Implement full CLI with search flow**

Rewrite `cmd/zpe/main.go`:

```go
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/brudil/zeropointeight/internal/config"
	"github.com/brudil/zeropointeight/internal/output"
	"github.com/brudil/zeropointeight/internal/search"
	"github.com/brudil/zeropointeight/internal/source"
	"github.com/fatih/color"
	"github.com/spf13/cobra"
)

var version = "dev"

var (
	flagTail     int
	flagSince    string
	flagFollow   bool
	flagServices string
	flagFormat   string
	flagConfig   string
	flagNoColor  bool
)

func main() {
	rootCmd := &cobra.Command{
		Use:     "zpe [pattern]",
		Short:   "Multi-service log search for local development",
		Version: version,
		Args:    cobra.MaximumNArgs(1),
		RunE:    runSearch,
		CompletionOptions: cobra.CompletionOptions{
			HiddenDefaultCmd: true,
		},
	}

	rootCmd.Flags().IntVarP(&flagTail, "tail", "n", 0, "max lines to read per service (default: 500 or config)")
	rootCmd.Flags().StringVarP(&flagSince, "since", "s", "", "time filter, e.g. 5m, 1h, 30s")
	rootCmd.Flags().BoolVarP(&flagFollow, "follow", "f", false, "tail all services in real time")
	rootCmd.Flags().StringVar(&flagServices, "services", "", "comma-separated list of service names")
	rootCmd.Flags().StringVar(&flagFormat, "format", "", "output format: prefixed or json")
	rootCmd.Flags().StringVarP(&flagConfig, "config", "c", "", "explicit path to zpe.toml")
	rootCmd.Flags().BoolVar(&flagNoColor, "no-color", false, "disable coloured output")

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func loadConfig() (*config.Config, error) {
	var configPath string
	if flagConfig != "" {
		configPath = flagConfig
	} else {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		configPath, err = config.Find(cwd)
		if err != nil {
			return nil, err
		}
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, err
	}

	configRoot := filepath.Dir(configPath)
	cfg.ResolvePaths(configRoot)
	return cfg, nil
}

func buildServices(cfg *config.Config) ([]search.ServiceEntry, error) {
	names := cfg.ServiceOrder
	if flagServices != "" {
		names = strings.Split(flagServices, ",")
		for _, name := range names {
			if _, ok := cfg.Services[name]; !ok {
				return nil, fmt.Errorf("unknown service %q (available: %s)", name, strings.Join(cfg.ServiceOrder, ", "))
			}
		}
	}

	var entries []search.ServiceEntry
	for _, name := range names {
		svc := cfg.Services[name]
		var src source.Source
		switch svc.Source {
		case "file":
			src = source.NewFileSource(svc.LogPath)
		case "docker-compose":
			src = source.NewDockerComposeSource(svc.ComposeFile, svc.Container)
		}
		entries = append(entries, search.ServiceEntry{Name: name, Source: src})
	}

	return entries, nil
}

func runSearch(cmd *cobra.Command, args []string) error {
	if !flagFollow && len(args) == 0 {
		return fmt.Errorf("pattern argument required (or use --follow)")
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	// Determine tail limit
	tail := cfg.DefaultTail
	if cmd.Flags().Changed("tail") {
		tail = flagTail
	}

	// Determine format
	format := cfg.Format
	if cmd.Flags().Changed("format") {
		format = flagFormat
	}

	// Handle --no-color
	if flagNoColor {
		color.NoColor = true
	}

	// Parse --since
	var since *time.Duration
	if flagSince != "" {
		d, err := time.ParseDuration(flagSince)
		if err != nil {
			return fmt.Errorf("invalid --since value %q: %w", flagSince, err)
		}
		since = &d
	}

	// Compile pattern
	var pattern *regexp.Regexp
	if len(args) > 0 {
		pattern, err = regexp.Compile(args[0])
		if err != nil {
			return fmt.Errorf("invalid regex %q: %w", args[0], err)
		}
	}

	// Build services
	services, err := buildServices(cfg)
	if err != nil {
		return err
	}

	// Run search
	results, err := search.Run(context.Background(), services, pattern, search.Options{
		Tail:  tail,
		Since: since,
	})
	if err != nil {
		return err
	}

	// Format output
	var formatter output.Formatter
	switch format {
	case "json":
		formatter = &output.JSONFormatter{}
	default:
		formatter = output.NewPrefixedFormatter(pattern, color.NoColor)
	}

	formatter.Format(os.Stdout, results)
	return nil
}
```

- [ ] **Step 3: Build and verify**

Run: `cd /Users/brudil/Projects/zeropointeight && go build ./cmd/zpe`
Expected: compiles without errors

- [ ] **Step 4: Test with a sample config and log file**

```bash
cd /tmp && mkdir -p zpe-test && cd zpe-test
cat > zpe.toml << 'EOF'
[services.app]
source = "file"
log_path = "./app.log"
EOF

cat > app.log << 'EOF'
2026-03-29T10:00:01Z INFO  Starting up
2026-03-29T10:00:02Z ERROR Connection timeout
2026-03-29T10:00:03Z INFO  Recovered
EOF

/Users/brudil/Projects/zeropointeight/zpe "ERROR"
```

Expected output:
```
[app] ERROR Connection timeout
```

- [ ] **Step 5: Clean up test files and binary, then commit**

```bash
rm -rf /tmp/zpe-test
cd /Users/brudil/Projects/zeropointeight && rm -f zpe
git add cmd/zpe/main.go go.mod go.sum
git commit -m "feat: CLI root command with search flow wiring"
```

---

### Task 13: List Subcommand

**Files:**
- Modify: `cmd/zpe/main.go`

- [ ] **Step 1: Add list subcommand to main.go**

Add the following function and wire it into `main()` with `rootCmd.AddCommand(listCmd())`:

```go
func listCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List configured services and their sources",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}

			// Find config path for display
			var configPath string
			if flagConfig != "" {
				configPath = flagConfig
			} else {
				cwd, _ := os.Getwd()
				configPath, _ = config.Find(cwd)
			}

			fmt.Fprintf(os.Stdout, "Services (from %s):\n\n", configPath)

			maxNameLen := 0
			for _, name := range cfg.ServiceOrder {
				if len(name) > maxNameLen {
					maxNameLen = len(name)
				}
			}

			for _, name := range cfg.ServiceOrder {
				svc := cfg.Services[name]
				switch svc.Source {
				case "file":
					fmt.Fprintf(os.Stdout, "  %-*s  file             %s\n", maxNameLen, name, svc.LogPath)
				case "docker-compose":
					fmt.Fprintf(os.Stdout, "  %-*s  docker-compose   %s → %s\n", maxNameLen, name, svc.ComposeFile, svc.Container)
				}
			}

			fmt.Fprintln(os.Stdout)
			return nil
		},
	}
}
```

Make sure `rootCmd.AddCommand(listCmd())` is already present in `main()`. It should be from Task 12. If not, add it.

- [ ] **Step 2: Build and test**

```bash
cd /Users/brudil/Projects/zeropointeight && go build -o zpe ./cmd/zpe
cd /tmp/zpe-test 2>/dev/null || (mkdir -p /tmp/zpe-test && cat > /tmp/zpe-test/zpe.toml << 'EOF'
[services.domain-api]
source = "docker-compose"
compose_file = "./docker-compose.yml"
container = "api"

[services.bff]
source = "file"
log_path = "./logs/bff.log"
EOF
)
cd /tmp/zpe-test && /Users/brudil/Projects/zeropointeight/zpe list
```

Expected output:
```
Services (from /tmp/zpe-test/zpe.toml):

  domain-api  docker-compose   /tmp/zpe-test/docker-compose.yml → api
  bff         file             /tmp/zpe-test/logs/bff.log

```

- [ ] **Step 3: Clean up and commit**

```bash
rm -rf /tmp/zpe-test
cd /Users/brudil/Projects/zeropointeight && rm -f zpe
git add cmd/zpe/main.go
git commit -m "feat: list subcommand showing configured services"
```

---

### Task 14: Validate Subcommand

**Files:**
- Modify: `cmd/zpe/main.go`

- [ ] **Step 1: Add validate subcommand**

Add the following function and wire it into `main()` with `rootCmd.AddCommand(validateCmd())`:

```go
func validateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Check config file for errors",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return fmt.Errorf("config error: %w", err)
			}

			var configPath string
			if flagConfig != "" {
				configPath = flagConfig
			} else {
				cwd, _ := os.Getwd()
				configPath, _ = config.Find(cwd)
			}

			fmt.Fprintf(os.Stdout, "Config: %s\n\n", configPath)

			allOk := true
			for _, name := range cfg.ServiceOrder {
				svc := cfg.Services[name]
				switch svc.Source {
				case "file":
					if _, err := os.Stat(svc.LogPath); os.IsNotExist(err) {
						fmt.Fprintf(os.Stdout, "  %-20s MISSING  %s\n", name, svc.LogPath)
						allOk = false
					} else {
						fmt.Fprintf(os.Stdout, "  %-20s OK       %s\n", name, svc.LogPath)
					}
				case "docker-compose":
					if _, err := os.Stat(svc.ComposeFile); os.IsNotExist(err) {
						fmt.Fprintf(os.Stdout, "  %-20s MISSING  %s\n", name, svc.ComposeFile)
						allOk = false
					} else {
						fmt.Fprintf(os.Stdout, "  %-20s OK       %s → %s\n", name, svc.ComposeFile, svc.Container)
					}
				}
			}

			fmt.Fprintln(os.Stdout)
			if !allOk {
				return fmt.Errorf("some services have missing files")
			}
			fmt.Fprintln(os.Stdout, "All services valid.")
			return nil
		},
	}
}
```

Make sure `rootCmd.AddCommand(validateCmd())` is present in `main()`.

- [ ] **Step 2: Build and verify**

Run: `cd /Users/brudil/Projects/zeropointeight && go build -o zpe ./cmd/zpe && rm -f zpe`
Expected: compiles without errors

- [ ] **Step 3: Commit**

```bash
git add cmd/zpe/main.go
git commit -m "feat: validate subcommand to check config and file existence"
```

---

### Task 15: Follow Mode

**Files:**
- Modify: `internal/source/file.go`
- Modify: `internal/source/file_test.go`
- Modify: `internal/source/docker.go`
- Modify: `cmd/zpe/main.go`

- [ ] **Step 1: Install fsnotify dependency**

Run: `cd /Users/brudil/Projects/zeropointeight && go get github.com/fsnotify/fsnotify`

- [ ] **Step 2: Write failing test for file Follow**

Add to `internal/source/file_test.go`:

```go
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

	// Read lines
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
```

Add `"time"` and `"fmt"` to file_test.go imports if not already present.

- [ ] **Step 3: Run test to verify it fails**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/source/ -run TestFileSourceFollow -v -timeout 10s`
Expected: FAIL — Follow returns "not implemented"

- [ ] **Step 4: Implement file Follow**

Replace the `Follow` method in `internal/source/file.go`:

```go
import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/brudil/zeropointeight/internal/timestamp"
	"github.com/fsnotify/fsnotify"
)

func (f *FileSource) Follow(ctx context.Context, lines chan<- string) error {
	file, err := os.Open(f.Path)
	if err != nil {
		return fmt.Errorf("log file not found: %s", f.Path)
	}
	defer file.Close()

	// Seek to end
	if _, err := file.Seek(0, io.SeekEnd); err != nil {
		return err
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("creating file watcher: %w", err)
	}
	defer watcher.Close()

	if err := watcher.Add(f.Path); err != nil {
		return fmt.Errorf("watching file: %w", err)
	}

	reader := bufio.NewReader(file)

	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-watcher.Events:
			if !ok {
				return nil
			}
			if event.Op&fsnotify.Write == fsnotify.Write {
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						break
					}
					// Trim trailing newline
					line = line[:len(line)-1]
					if line != "" {
						select {
						case lines <- line:
						case <-ctx.Done():
							return nil
						}
					}
				}
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return nil
			}
			return fmt.Errorf("file watcher error: %w", err)
		}
	}
}
```

- [ ] **Step 5: Run test to verify it passes**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./internal/source/ -run TestFileSourceFollow -v -timeout 10s`
Expected: PASS

- [ ] **Step 6: Implement docker compose Follow**

Update `Follow` method in `internal/source/docker.go`:

```go
import (
	"bufio"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"strconv"
	"time"
)

func (d *DockerComposeSource) Follow(ctx context.Context, lines chan<- string) error {
	args := []string{
		"compose", "-f", d.ComposeFile,
		"logs", d.Container, "--no-log-prefix",
		"-f", "--tail", "0",
	}

	cmd := exec.CommandContext(ctx, "docker", args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("docker compose follow: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("docker compose follow: %w", err)
	}

	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := scanner.Text()
		select {
		case lines <- line:
		case <-ctx.Done():
			cmd.Process.Kill()
			return nil
		}
	}

	return cmd.Wait()
}
```

- [ ] **Step 7: Wire follow mode into CLI**

Add follow mode handling to `cmd/zpe/main.go`. Replace the `runSearch` function body's final section (after building services) to handle the `--follow` case:

```go
func runSearch(cmd *cobra.Command, args []string) error {
	if !flagFollow && len(args) == 0 {
		return fmt.Errorf("pattern argument required (or use --follow)")
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	// Determine tail limit
	tail := cfg.DefaultTail
	if cmd.Flags().Changed("tail") {
		tail = flagTail
	}

	// Determine format
	format := cfg.Format
	if cmd.Flags().Changed("format") {
		format = flagFormat
	}

	// Handle --no-color
	if flagNoColor {
		color.NoColor = true
	}

	// Parse --since
	var since *time.Duration
	if flagSince != "" {
		d, err := time.ParseDuration(flagSince)
		if err != nil {
			return fmt.Errorf("invalid --since value %q: %w", flagSince, err)
		}
		since = &d
	}

	// Compile pattern
	var pattern *regexp.Regexp
	if len(args) > 0 {
		pattern, err = regexp.Compile(args[0])
		if err != nil {
			return fmt.Errorf("invalid regex %q: %w", args[0], err)
		}
	}

	// Build services
	services, err := buildServices(cfg)
	if err != nil {
		return err
	}

	if flagFollow {
		return runFollow(services, pattern, format)
	}

	// Non-follow: search mode
	results, err := search.Run(context.Background(), services, pattern, search.Options{
		Tail:  tail,
		Since: since,
	})
	if err != nil {
		return err
	}

	var formatter output.Formatter
	switch format {
	case "json":
		formatter = &output.JSONFormatter{}
	default:
		formatter = output.NewPrefixedFormatter(pattern, color.NoColor)
	}

	formatter.Format(os.Stdout, results)
	return nil
}

func runFollow(services []search.ServiceEntry, pattern *regexp.Regexp, format string) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle SIGINT
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	go func() {
		<-sigCh
		cancel()
	}()

	type taggedLine struct {
		Service string
		Line    string
	}

	lineCh := make(chan taggedLine, 100)

	// Compute max name length for padding
	maxNameLen := 0
	for _, svc := range services {
		if len(svc.Name)+2 > maxNameLen {
			maxNameLen = len(svc.Name) + 2
		}
	}

	// Start a goroutine per service
	for _, svc := range services {
		svc := svc
		go func() {
			svcLines := make(chan string, 100)
			go func() {
				if err := svc.Source.Follow(ctx, svcLines); err != nil {
					paddedPrefix := fmt.Sprintf("%-*s", maxNameLen, fmt.Sprintf("[%s]", svc.Name))
					fmt.Fprintf(os.Stderr, "%s WARN: %s\n", paddedPrefix, err)
				}
			}()
			for {
				select {
				case line := <-svcLines:
					lineCh <- taggedLine{Service: svc.Name, Line: line}
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	// Read and print lines
	for {
		select {
		case tl := <-lineCh:
			if pattern != nil && !pattern.MatchString(tl.Line) {
				continue
			}
			paddedPrefix := fmt.Sprintf("%-*s", maxNameLen, fmt.Sprintf("[%s]", tl.Service))
			switch format {
			case "json":
				fmt.Fprintf(os.Stdout, "{\"service\":%q,\"line\":%q}\n", tl.Service, tl.Line)
			default:
				fmt.Fprintf(os.Stdout, "%s %s\n", paddedPrefix, tl.Line)
			}
		case <-ctx.Done():
			return nil
		}
	}
}
```

Add to imports in main.go:
```go
"os/signal"
```

- [ ] **Step 8: Build and verify compilation**

Run: `cd /Users/brudil/Projects/zeropointeight && go build -o zpe ./cmd/zpe && rm -f zpe`
Expected: compiles without errors

- [ ] **Step 9: Run all tests**

Run: `cd /Users/brudil/Projects/zeropointeight && go test ./... -v -timeout 30s`
Expected: all PASS

- [ ] **Step 10: Commit**

```bash
git add internal/source/file.go internal/source/file_test.go internal/source/docker.go cmd/zpe/main.go go.mod go.sum
git commit -m "feat: follow mode with file watching and docker compose log streaming"
```

---

## Self-Review Checklist

### Spec Coverage

| Spec Requirement | Task |
|---|---|
| TOML config parsing | Task 2 |
| Config path walk | Task 3 |
| Path resolution relative to config root | Task 3 |
| `--config` override | Task 12 |
| File source ReadLines | Task 4 |
| File source Follow | Task 15 |
| Docker compose source ReadLines | Task 7 |
| Docker compose source Follow | Task 15 |
| Timestamp parsing (5 formats) | Task 5 |
| `--since` filtering (file) | Task 6 |
| `--since` passthrough (docker) | Task 7 |
| Regex search | Task 8 |
| Prefixed output with padding | Task 9 |
| JSON output (JSONL) | Task 10 |
| Colour (ERROR=red, WARN=yellow, match=bold, prefix=dim) | Task 11 |
| `--tail` flag with config default | Task 12 |
| `--services` filter | Task 12 |
| `--format` flag with config default | Task 12 |
| `--no-color` flag | Task 12 |
| `--version` flag | Task 12 |
| `--follow` flag | Task 15 |
| `zpe list` subcommand | Task 13 |
| `zpe validate` subcommand | Task 14 |
| Service order from config file | Task 2 |
| Inline warnings for broken services | Task 8, 9 |
| Exit codes per spec | Task 12 |
| Missing file/container graceful handling | Task 4, 7, 8 |
| SIGINT handling in follow mode | Task 15 |
| TTY detection for colour | Task 11 |
| Docker 10s timeout | Task 7 |
