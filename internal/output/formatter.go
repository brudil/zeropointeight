package output

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"

	"github.com/brudil/zeropointeight/internal/search"
	"github.com/fatih/color"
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
