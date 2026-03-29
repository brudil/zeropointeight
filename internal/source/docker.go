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
