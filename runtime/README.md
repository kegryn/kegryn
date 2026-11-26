# Python runtime container

The Python runtime is built from the repository root so its source package and
project metadata are installed together:

```sh
docker build -f runtime/Dockerfile -t kegryn/runtime .
```

The container runs as the unprivileged `kegryn` user and listens on port
`8090`. The initial service host exposes:

- `GET /healthz` — process liveness.
- `GET /readyz` — runtime readiness; returns HTTP 503 until an agent/pipeline is configured.
- `GET /v1/runtime` — runtime transport and integration status.

The current HTTP host is a bootstrap transport, not a voice-session API. It
does not register an agent, construct provider adapters, process audio, or
connect to RTPengine. Those operations require an explicit agent/pipeline
composition and a separately specified media bridge. The status endpoint
reports these capabilities as unconfigured rather than implying that calls
can already be processed.

Configuration:

| Variable | Default | Purpose |
| --- | --- | --- |
| `RUNTIME_HTTP_HOST` | `0.0.0.0` | Bind address inside the container |
| `RUNTIME_HTTP_PORT` | `8090` | Private HTTP listener |
| `LOG_LEVEL` | `INFO` | Process log level |

The Compose service does not publish the runtime port on the host. The Go
server can reach it over the private `proxy` network. The runtime also joins
`egress` for future outbound STT/LLM/TTS provider connections.
