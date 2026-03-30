# zpe — Multi-service log search for local development

`log(7) ≈ 0.845` — close enough to 007.

## Installation

```bash
go install github.com/brudil/zeropointeight/cmd/zpe@latest
```

## Quick start

Create a `zpe.toml` in your project root:

```toml
[services.api]
source = "file"
log_path = "./logs/api.log"

[services.worker]
source = "docker-compose"
compose_file = "./docker-compose.yml"
container = "worker"
```

Then search:

```bash
zpe "trace-id-abc"
```

## Usage

```
zpe [pattern]            Search all services for a regex pattern
zpe list                 Show configured services
zpe validate             Check config file for errors
```

### Searching

```bash
# Search all services for a string
zpe "trace-id-abc"

# Search with regex
zpe "ERROR.*timeout"

# Limit output per service
zpe "trace-id-abc" --tail 200

# Time-based filtering
zpe "ERROR" --since 5m

# Search specific services only
zpe "trace-id-abc" --services api,worker

# JSON output (one object per line, pipe to jq)
zpe "ERROR" --format json
```

### Following

```bash
# Tail all services in real time
zpe --follow

# Follow with filter
zpe --follow "ERROR"
```

Press Ctrl-C to stop.

### Listing services

```bash
zpe list
```

```
Services (from /home/user/project/zpe.toml):

  api     file             /home/user/project/logs/api.log
  worker  docker-compose   /home/user/project/docker-compose.yml → worker
```

### Validating config

```bash
zpe validate
```

```
Config: /home/user/project/zpe.toml

  api                  OK       /home/user/project/logs/api.log
  worker               MISSING  /home/user/project/docker-compose.yml

some services have missing files
```

## Flags

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--tail` | `-n` | 500 | Max lines to read per service |
| `--since` | `-s` | — | Time filter: `5m`, `1h`, `30s` |
| `--follow` | `-f` | false | Tail all services in real time |
| `--services` | — | all | Comma-separated service names to search |
| `--format` | — | `prefixed` | Output format: `prefixed` or `json` |
| `--config` | `-c` | — | Explicit path to `zpe.toml` |
| `--no-color` | — | false | Disable coloured output |
| `--version` | — | — | Print version and exit |

## Configuration

### File format

TOML. The file is named `zpe.toml`.

```toml
# Optional defaults
default_tail = 500
format = "prefixed"

[services.api]
source = "file"
log_path = "./logs/api.log"

[services.worker]
source = "docker-compose"
compose_file = "./docker-compose.yml"
container = "worker"

[services.postgres]
source = "docker-compose"
compose_file = "./docker-compose.yml"
container = "pg"
```

### Config discovery

When invoked, `zpe` walks up the directory tree from the current working directory looking for `zpe.toml`. This means you can run it from anywhere within your project.

Use `--config /path/to/zpe.toml` to skip the walk and use a specific file.

### Path resolution

All paths in `zpe.toml` are resolved relative to the directory containing the config file, not relative to your current working directory.

### Service order

Results are grouped by service in the order they appear in the config file.

## Sources

### `file`

Reads a log file from disk.

```toml
[services.api]
source = "file"
log_path = "./logs/api.log"
```

| Field | Required | Description |
|-------|----------|-------------|
| `source` | yes | Must be `"file"` |
| `log_path` | yes | Path to log file, relative to config root |

If the file does not exist, a warning is printed and other services are still searched.

### `docker-compose`

Shells out to `docker compose logs`.

```toml
[services.worker]
source = "docker-compose"
compose_file = "./docker-compose.yml"
container = "worker"
```

| Field | Required | Description |
|-------|----------|-------------|
| `source` | yes | Must be `"docker-compose"` |
| `compose_file` | yes | Path to docker-compose.yml, relative to config root |
| `container` | yes | Service name as defined in the compose file |

If the compose file is missing or the container is not running, a warning is printed and other services are still searched. A 10-second timeout is applied to docker commands.

## Output

### Prefixed (default)

```
[api]    2026-03-29T10:00:01Z INFO  Processing request trace-abc
[api]    2026-03-29T10:00:02Z ERROR Failed to compute hazard score
[worker] 2026-03-29T10:00:02Z INFO  Retrying task for trace-abc
```

Service name prefixes are padded to align log content.

### JSON

With `--format json` or `format = "json"` in config:

```json
{"service":"api","line":"2026-03-29T10:00:01Z INFO  Processing request trace-abc"}
{"service":"api","line":"2026-03-29T10:00:02Z ERROR Failed to compute hazard score"}
```

One JSON object per line (JSONL). Pipe to `jq` for further processing.

## Colour

When outputting to a terminal:

- Service name brackets: dim
- Lines containing `ERROR` or `FATAL`: red
- Lines containing `WARN`: yellow
- Matched regex pattern: bold
- zpe warnings: yellow

Colour is automatically disabled when piping to another process. Use `--no-color` to force it off.

## Time filtering

`--since` accepts Go duration strings: `5m`, `1h`, `30s`, `2h30m`.

For file sources, timestamps are parsed from the start of each line. Supported formats:

- `2026-03-29T10:00:01Z` (ISO 8601)
- `2026-03-29T10:00:01.123Z` (ISO 8601 with milliseconds)
- `2026-03-29T10:00:01+05:30` (ISO 8601 with offset)
- `29/Mar/2026:10:00:01 +0000` (common log format)
- `2026-03-29 10:00:01` (simple datetime)
- `2026-03-29 10:00:01.123 +00:00` (.NET default)

Lines without a recognisable timestamp are always included.

For docker-compose sources, `--since` is passed directly to `docker compose logs`.

## Error handling

A broken service does not prevent searching the others.

| Condition | Behaviour |
|-----------|-----------|
| Config file not found | Error, exit 1 |
| Config parse error | Error, exit 1 |
| Log file missing | Warning in output, continue |
| Compose file missing | Warning in output, continue |
| Container not running | Warning in output, continue |
| Invalid regex | Error, exit 1 |
| No pattern (non-follow) | Error, exit 1 |
| Unknown `--services` name | Error, exit 1 |
| Zero results | Exit 0, no output |

## Agent integration

Add to your project's `AGENTS.md`, `CLAUDE.md`, or equivalent:

```markdown
## Log Search

Use `zpe "<pattern>"` to search across all local service logs.
Configured via `zpe.toml` at the project root.

- `zpe "trace-id"` — find all log lines for a trace
- `zpe "ERROR"` — find all errors across all services
- `zpe "ERROR" --since 5m` — errors in the last 5 minutes
- `zpe "ERROR" --services api,worker` — errors in specific services
- `zpe list` — show configured services
```

No MCP server, no protocol registration. Any agent that can run shell commands can use `zpe`.
