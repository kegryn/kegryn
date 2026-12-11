# Kegryn

Kegryn is a carrier-grade runtime for deploying autonomous voice agents, eliminating standing credentials by verifying live call state and minting ephemeral, single-task tokens on every tool invocation.

## Repository layout

| Path          | Purpose                                                                      |
| ------------- | ---------------------------------------------------------------------------- |
| `runtime/`    | Python voice-agent runtime (Python 3.12, managed with uv)                    |
| `server/`     | Go control plane and HTTP API                                                |
| `proto/`      | Protocol Buffer contracts                                                    |
| `clients/`    | Bun/Turborepo workspace for the Vercel-deployed web and console applications |
| `containers/` | Telephony service container definitions                                      |
| `deploy/`     | Compose deployment for backend services and Caddy configuration              |

See [CONTRIBUTING.md](CONTRIBUTING.md) for workflow and validation guidance, and [SECURITY.md](SECURITY.md) for reporting vulnerabilities.
