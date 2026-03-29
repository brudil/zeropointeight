package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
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
	rootCmd.PersistentFlags().StringVarP(&flagConfig, "config", "c", "", "explicit path to zpe.toml")
	rootCmd.PersistentFlags().BoolVar(&flagNoColor, "no-color", false, "disable coloured output")

	rootCmd.AddCommand(listCmd())
	rootCmd.AddCommand(validateCmd())

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func loadConfig() (*config.Config, string, error) {
	var configPath string
	if flagConfig != "" {
		configPath = flagConfig
	} else {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, "", err
		}
		configPath, err = config.Find(cwd)
		if err != nil {
			return nil, "", err
		}
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, "", err
	}

	configRoot := filepath.Dir(configPath)
	cfg.ResolvePaths(configRoot)
	return cfg, configPath, nil
}

func buildServices(cfg *config.Config) ([]search.ServiceEntry, error) {
	names := cfg.ServiceOrder
	if flagServices != "" {
		parts := strings.Split(flagServices, ",")
		names = make([]string, 0, len(parts))
		for _, p := range parts {
			names = append(names, strings.TrimSpace(p))
		}
		for _, name := range names {
			if _, ok := cfg.Services[name]; !ok {
				return nil, fmt.Errorf("unknown service %q (available: %s)", name, strings.Join(cfg.ServiceOrder, ", "))
			}
		}
	}

	if len(names) == 0 {
		return nil, fmt.Errorf("no services match filter")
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

	cfg, _, err := loadConfig()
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

	maxNameLen := 0
	for _, svc := range services {
		if len(svc.Name)+2 > maxNameLen {
			maxNameLen = len(svc.Name) + 2
		}
	}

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

func listCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List configured services and their sources",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, configPath, err := loadConfig()
			if err != nil {
				return err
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

func validateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "validate",
		Short: "Check config file for errors",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, configPath, err := loadConfig()
			if err != nil {
				return fmt.Errorf("config error: %w", err)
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
