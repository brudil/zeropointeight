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
