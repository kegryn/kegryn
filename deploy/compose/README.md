# Run Kegryn with Docker Compose

Run these commands from the repository root using [docker.yaml](docker.yaml).

> **Before starting**, restrict SIP traffic to trusted sources. Compose publishes
> OpenSIPS on host ports 5060–5062. Review the [published ports](operations.md#published-ports).

## Configure once

Skip these commands if you already have an environment file and TURN secret.

```sh
cp -n .env.example .env
install -d -m 700 deploy/compose/secrets
secret=deploy/compose/secrets/turn_shared_secret
test -s "$secret" || openssl rand -hex 32 > "$secret"
chmod 444 "$secret"
```

1. Replace the password, encryption key and AUTH_HMAC_KEYS (use openssl rand -hex 32)
   in `.env`. Set `FRONTEND_URL` to your Console origin.
2. Configure the [private gRPC credentials](operations.md#private-grpc-credentials).
   Set `SILERO_VAD_FILE` and `RUNTIME_PROVIDERS_FILE` to the absolute paths
   of the [voice files](voice.md#runtime-files).
3. Set `RTPENGINE_ADVERTISED_IP` and `TURN_EXTERNAL_IP`. Install the
   [OpenSIPS and Coturn certificates](operations.md#certificates) and create
   the [Coturn override](operations.md#coturn-override) for the full stack.

## Start and check

```sh
kegryn_compose() {
  docker compose --env-file .env -f deploy/compose/docker.yaml -f turn.local.yaml "$@"
}

kegryn_compose config --quiet
kegryn_compose up -d --build
kegryn_compose ps
kegryn_compose exec server wget -qO- http://127.0.0.1:8080/readyz
```

Expect `ready` once the API and its dependencies are available. On a fresh
database, apply the [migrations](../../server/migrations/) in order before provisioning.

## Guides

- [Voice](voice.md) — configure providers, route a call and manage agent tools.
- [Operations](operations.md) — check ports, certificates, health and shutdown.
- [Single-machine deployment](operations.md#single-machine-deployment) — size private workers and configure database backups.
- [Recordings](recordings.md) — configure private storage and rotate credentials.
