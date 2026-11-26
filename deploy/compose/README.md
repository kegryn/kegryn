# Kegryn Compose deployment

This Compose stack provides the Kegryn API, data services, SIP signaling, and
media relay. Container topology and internal ports use fixed defaults; only
deployment-specific values belong in the environment file.

## Configure

From the repository root:

```sh
cp deploy/compose/.env.example deploy/compose/.env
```

Set `SIP_DOMAIN` and `POSTGRES_PASSWORD`. Set the advertised public address
variables only when the host is behind NAT or the media services need an
explicit public address:

- `RTPENGINE_ADVERTISED_IP`: public address advertised by RTPengine.
- `TURN_EXTERNAL_IP`: Coturn external address or Coturn-supported
  public/private address mapping.

Create the Coturn shared secret file:

```sh
mkdir -p deploy/compose/secrets
openssl rand -hex 32 > deploy/compose/secrets/turn_shared_secret
chmod 600 deploy/compose/secrets/turn_shared_secret
```

The secret is mounted into Coturn at `/run/secrets/turn_shared_secret`.
It is deliberately not supplied through an environment variable and must
never be committed.

Optional Coturn TLS certificates can be mounted at:

- `deploy/compose/certs/coturn/tls.crt`
- `deploy/compose/certs/coturn/tls.key`

When both files exist, Coturn enables its TLS listener on TCP 5349. Without
both files, TLS is disabled. Provision and renew certificates outside the
container.

## Start

```sh
docker compose --env-file deploy/compose/.env \
  -f deploy/compose/docker.yaml up -d --build
```

## Fixed service ports

| Service | Ports | Exposure |
|---|---|---|
| Caddy | TCP 80/443, UDP 443 | Public |
| OpenSIPS | UDP/TCP 5060 | Host loopback only |
| RTPengine | UDP 30000-39999 | Public media relay |
| Coturn | UDP/TCP 3478, TCP 5349 (TLS), UDP 49160-49200 | Public TURN |
| RTPengine NG | UDP 2223 | Private SIP-control network only |
| PostgreSQL | TCP 5432 | Private data network only |
| Valkey | TCP 6379 | Private data network only |
| NATS | TCP 4222/8222 | Private events network only |

The RTPengine and Coturn media ranges are fixed in the container configuration
and must remain aligned with the published Compose ranges.

## Network boundaries

- `edge`: Caddy's public-facing network.
- `proxy`: private Caddy-to-server path.
- `egress`: outbound connectivity for the API server.
- `data`: API, PostgreSQL, and Valkey.
- `events`: API and NATS.
- `sip_control`: OpenSIPS and RTPengine NG control.
- `media`: RTPengine and Coturn media traffic.

PostgreSQL, Valkey, and NATS have no published host ports. OpenSIPS is bound to
loopback until SIP authentication and tenant admission policy are implemented.
Do not expose SIP publicly before those controls are in place.
