# Kegryn

Kegryn is a carrier-grade runtime for deploying autonomous voice agents. It verifies live call state and issues ephemeral, single-task authorization for tool invocations, avoiding standing tool credentials.

Kegryn follows **Bring Your Own Carrier (BYOC)** and **Bring Your Own Model (BYOM)**: customers connect their telephony and model providers.

## Repository layout

| Path | Purpose |
| --- | --- |
| `runtime/` | Python voice-agent runtime (Python 3.14+, managed with uv) |
| `server/` | Go control plane and HTTP API |
| `proto/` | Protocol Buffer contracts |
| `clients/` | Bun/Turborepo workspace for the web and console applications |
| `containers/` | Telephony service container definitions |
| `deploy/` | Compose deployment and Caddy configuration |

## Prerequisites

Install the tools needed for the part of the project you are working on:

- Go version specified in `server/go.mod`
- Python 3.14 and [uv](https://docs.astral.sh/uv/)
- [Bun](https://bun.sh/) version specified in `clients/package.json`
- Docker Engine and Docker Compose v2 for container workflows
- Make (optional; the root Makefile provides convenient commands)

## Getting started

1. Copy the local environment template and set a unique development database password:

   ```sh
   cp .env.example .env
   ```

2. Install dependencies:

   ```sh
   make setup
   ```

3. Run checks:

   ```sh
   make check
   ```

The root Makefile is a command dispatcher; each component retains its own dependency manifest and lockfile. Run `make help` to see available targets.

## Local services and deployment

The root `compose.yaml` includes the existing deployment stack in `deploy/compose/docker.yaml`. Review `deploy/Caddyfile` before starting the full stack: it currently routes the production Kegryn hostnames and expects DNS/TLS to be configured. This compose entry point is not a localhost-only development stack.

```sh
docker compose config
docker compose up -d
```

The current compose stack includes PostgreSQL, Valkey, NATS JetStream, the Go server, Caddy, and both client apps. The Python runtime and telephony containers are not yet wired into this compose stack.

## Development notes

- Keep provider credentials and other secrets out of source control. Use `.env` for local configuration.
- Runtime dependencies and quality tools are declared in `runtime/pyproject.toml` and pinned by `runtime/uv.lock`.
- Client workspace scripts and versions are declared under `clients/`.
- The Go server is a separate Go module under `server/`; use its module commands when working there.
- Protocol contract generation configuration is maintained under `proto/`.

See [CONTRIBUTING.md](CONTRIBUTING.md) for workflow and validation guidance, and [SECURITY.md](SECURITY.md) for reporting vulnerabilities.
