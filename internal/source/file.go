package source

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
	file, err := os.Open(f.Path)
	if err != nil {
		return fmt.Errorf("log file not found: %s", f.Path)
	}
	defer file.Close()

	// Seek to end of file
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
