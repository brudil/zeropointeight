package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

// Config holds the parsed configuration for zpe.
type Config struct {
	DefaultTail  int                      `toml:"default_tail"`
	Format       string                   `toml:"format"`
	Services     map[string]ServiceConfig `toml:"services"`
	ServiceOrder []string
}

// ServiceConfig holds the configuration for a single service.
type ServiceConfig struct {
	Source      string `toml:"source"`
	LogPath     string `toml:"log_path"`
	ComposeFile string `toml:"compose_file"`
	Container   string `toml:"container"`
}

// Parse parses a TOML string and returns a validated Config.
func Parse(input string) (*Config, error) {
	var cfg Config
	meta, err := toml.Decode(input, &cfg)
	if err != nil {
		return nil, fmt.Errorf("toml parse error: %w", err)
	}

	// Extract service order from meta keys (preserves TOML file order).
	for _, key := range meta.Keys() {
		if len(key) == 2 && key[0] == "services" {
			cfg.ServiceOrder = append(cfg.ServiceOrder, key[1])
		}
	}

	// Apply defaults.
	if cfg.DefaultTail == 0 {
		cfg.DefaultTail = 500
	}
	if cfg.Format == "" {
		cfg.Format = "prefixed"
	}

	// Validate.
	if err := validate(&cfg); err != nil {
		return nil, err
	}

	return &cfg, nil
}

// Load reads a TOML file from path and calls Parse.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}
	return Parse(string(data))
}

// ResolvePaths joins configRoot with any relative LogPath and ComposeFile fields.
func (c *Config) ResolvePaths(configRoot string) {
	for name, svc := range c.Services {
		if svc.LogPath != "" && !filepath.IsAbs(svc.LogPath) {
			svc.LogPath = filepath.Join(configRoot, svc.LogPath)
		}
		if svc.ComposeFile != "" && !filepath.IsAbs(svc.ComposeFile) {
			svc.ComposeFile = filepath.Join(configRoot, svc.ComposeFile)
		}
		c.Services[name] = svc
	}
}

func validate(cfg *Config) error {
	if len(cfg.Services) == 0 {
		return fmt.Errorf("no services defined")
	}

	if cfg.Format != "prefixed" && cfg.Format != "json" {
		return fmt.Errorf("invalid format %q: must be \"prefixed\" or \"json\"", cfg.Format)
	}

	for name, svc := range cfg.Services {
		if svc.Source == "" {
			return fmt.Errorf("service %q: missing source", name)
		}
		switch svc.Source {
		case "file":
			if svc.LogPath == "" {
				return fmt.Errorf("service %q: missing log_path", name)
			}
		case "docker-compose":
			if svc.ComposeFile == "" {
				return fmt.Errorf("service %q: missing compose_file", name)
			}
			if svc.Container == "" {
				return fmt.Errorf("service %q: missing container", name)
			}
		default:
			return fmt.Errorf("service %q: unknown source type %q", name, svc.Source)
		}
	}

	return nil
}
