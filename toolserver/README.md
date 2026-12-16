# MCP Tool Server

A standalone Streamable HTTP MCP host with a shared tool catalog. Native tools
run in-process; upstream MCP providers run as child processes over stdio and
are published through the same catalog.

The initial build bundles the Grafana MCP provider and registers the native
`day.get` tool. Grafana tools are published with the `grafana.` prefix. The
server also provides native GitHub issue tools: `github.create_issue`,
`github.search_issues`, `github.comment_issue`, and `github.closes_issue`.
GitHub tools use `GITHUB_TOKEN` (or `GH_TOKEN`) and a target supplied by
`GH_REPO` (either `owner/repo` or a repository name with `GH_OWNER` /
`REPO_OWNER` configured). When the owner is omitted, the authenticated GitHub
user is resolved through the API.

The server remains useful when Grafana is unavailable: native tools and MCP
catalog discovery still work.

## Build and test

Requires Go 1.26+ and Docker.

```sh
go test ./...
docker build -t toolserver:local .
```

The Docker build runs the Go test suite before compiling the runtime. The final
image bundles `grafana/mcp-grafana:2.3.0` and the standalone `toolserver`
binary.

## Run

```sh
docker run --rm -p 127.0.0.1:8000:8000 toolserver:local
```

The MCP endpoint is `http://127.0.0.1:8000/mcp`; the health endpoint is
`http://127.0.0.1:8000/healthz`.

## Configuration

| Variable | Default | Purpose |
|---|---|---|
| `TOOLSERVER_ADDR` | `0.0.0.0:8000` | HTTP listen address |
| `TOOLSERVER_HEALTH_URL` | `http://127.0.0.1:8000/healthz` | Health-check target |
| `TOOLSERVER_ALLOWED_HOSTS` | loopback hosts | Additional exact Host allowlist entries |
| `TOOLSERVER_ALLOWED_ORIGINS` | empty | Additional exact browser Origin allowlist entries; loopback browser origins are allowed by default |
| `GRAFANA_URL` | provider default | Grafana server URL |
| `GRAFANA_USERNAME` | provider default | Grafana username |
| `GRAFANA_PASSWORD` | provider default | Grafana password |
| `GRAFANA_SERVICE_ACCOUNT_TOKEN` | empty | Alternative Grafana service-account token |
| `GRAFANA_MCP_BIN` | `/app/mcp-grafana` | Bundled Grafana MCP executable |

Host values are exact matches. Loopback Host entries remain allowed when
additional hosts are configured. HTTP(S) browser origins whose hostname is
`localhost` or a loopback IP address are accepted by default, regardless of
their development-server port. Other origins must be explicitly listed in
`TOOLSERVER_ALLOWED_ORIGINS`. CORS preflight support is provided only after
the origin passes that policy.

## MCP behavior

- One stateless Streamable HTTP endpoint: `/mcp`.
- `day.get` requires the caller's IANA timezone; the server never assumes the
  container timezone.
- Upstream provider tools are namespaced and dispatched through one catalog.
- The initial Grafana provider runs with writes disabled and does not require a
  Grafana service to be running for catalog discovery.
