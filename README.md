# zeropointeight

One command to search all your local service logs.

```bash
zpe "trace-id-abc"
```

```
[api]    2026-03-29T10:00:01Z INFO  Processing request trace-abc
[api]    2026-03-29T10:00:02Z ERROR Failed to compute hazard score
[worker] 2026-03-29T10:00:02Z INFO  Retrying task for trace-abc
[bff]    2026-03-29T10:00:02Z ERROR Upstream 500 for trace-abc
```

Point it at log files and docker compose services via a `zpe.toml`. It reads files, shells out to `docker compose logs`, and prints everything with aligned service prefixes. That's it.

## Install

```bash
go install github.com/brudil/zeropointeight/cmd/zpe@latest
```

## Configure

```toml
# zpe.toml
[services.api]
source = "file"
log_path = "./logs/api.log"

[services.worker]
source = "docker-compose"
compose_file = "./docker-compose.yml"
container = "worker"
```

Drop this in your project root. `zpe` finds it by walking up from your current directory.

## Use

```bash
zpe "ERROR"                          # search everything
zpe "ERROR" --since 5m               # last 5 minutes
zpe "ERROR" --services api,worker    # specific services
zpe --follow                         # tail -f across all services
zpe --follow "ERROR"                 # tail -f with filter
zpe list                             # show configured services
zpe "ERROR" --format json | jq .     # JSON output
```

## Docs

Full reference: **[MANUAL.md](MANUAL.md)**

## Why

AI coding agents (and humans) need a single command to search logs without knowing where each service writes them. `zpe` is that command. No daemon, no UI, no MCP server. Just a binary that reads files and runs `docker compose logs`.

`log(7) ≈ 0.845` — close enough to 007.

## License

MIT
