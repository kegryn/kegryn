# Kegryn

Kegryn is a carrier-grade runtime for deploying autonomous voice agents, eliminating standing credentials by verifying live call state and minting ephemeral, single-task tokens on every tool invocation.

Kegryn follows **Bring Your Own Carrier (BYOC)** and **Bring Your Own Model (BYOM)**: customers connect their telephony and model providers.

## Repository layout

| Path | Purpose |
| --- | --- |
| `runtime/` | Python voice-agent runtime (Python 3.14+, managed with uv) |
| `server/` | Go control plane and HTTP API |
| `proto/` | Protocol Buffer contracts |
| `clients/` | Bun/Turborepo workspace for the Vercel-deployed web and console applications |
| `containers/` | Telephony service container definitions |
| `deploy/` | Compose deployment for backend services and Caddy configuration |

## Prerequisites

Install the tools needed for the part of the project you are working on:

- Go version specified in `server/go.mod`
- Python 3.14 and [uv](https://docs.astral.sh/uv/)
- [Bun](https://bun.sh/) version specified in `clients/package.json`
- Docker Engine and Docker Compose v2 for local backend/container workflows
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

The Compose stack runs backend infrastructure, the Go API, and Caddy. The web and console applications are deployed independently on Vercel; they are not built or served by this Compose stack.

Review `deploy/Caddyfile` before starting the backend stack: it routes the API hostname and expects DNS/TLS to be configured.

```sh
docker compose config
docker compose up -d
```

The current Compose stack includes PostgreSQL, Valkey, NATS JetStream, the Go server, and Caddy. The Python runtime, client applications, and telephony containers are not wired into this Compose stack.

## Development notes

- Keep provider credentials and other secrets out of source control. Use `.env` for local configuration.
- Runtime dependencies and quality tools are declared in `runtime/pyproject.toml` and pinned by `runtime/uv.lock`.
- Client workspace scripts and versions are declared under `clients/`; deploy each Next.js app from its own Vercel project root.
- The Go server is a separate Go module under `server/`; use its module commands when working there.
- Protocol contract generation configuration is maintained under `proto/`.

See [CONTRIBUTING.md](CONTRIBUTING.md) for workflow and validation guidance, and [SECURITY.md](SECURITY.md) for reporting vulnerabilities.
