# Compose operations

[Back to setup](README.md) · [Compose file](docker.yaml)

## Published ports

| Service | TCP | UDP |
| --- | --- | --- |
| Caddy | 80, 443 | 443 |
| OpenSIPS | 5060, 5061 (TLS), 5062 (WSS) | 5060 |
| RTPengine | — | 30000–39999 |
| Coturn | 3478, 5349 (TLS) | 3478, 49160–49200 |

Restrict SIP ingress to the intended peers. Keep the relay port ranges aligned
with the container configuration. Set `RTPENGINE_ADVERTISED_IP` to
the public media address and `TURN_EXTERNAL_IP` to the public address or the
Coturn public/private mapping.

PostgreSQL, Valkey, NATS, RTPengine NG and the runtime control services have
no published host ports. The [Compose file](docker.yaml) defines network membership.

## Certificates

| Service | Files under `deploy/compose/certs/` |
| --- | --- |
| OpenSIPS | `opensips/fullchain.pem`, `opensips/privkey.pem` and `opensips/carrier-ca.pem` |
| Coturn | `coturn/fullchain.pem` and `coturn/privkey.pem` |

Compose mounts the OpenSIPS certificate directory read-only. Supply the carrier
CA bundle before startup, even when using the system trust roots. Renew these
files on the host. Keep the TURN secret in its private parent directory.

The `runtime-pki` service issues separate mTLS identities for Go, Python, the
health probe and the signaling adapter. It checks hourly and renews 90-day
service certificates with 30 days remaining. Preserve `runtime_ca`,
`runtime_client_tls`, `runtime_python_tls` and `runtime_media_tls` across upgrades.
If the CA key is lost, reissue all dependent identities together.

## Coturn override

The [Coturn entrypoint](../../containers/coturn/entrypoint.sh) requires a realm,
a secret source and readable TLS files. The base Compose service mounts the
secret and certificates but omits their paths and the realm. Save this override
as `turn.local.yaml` in the repository root and replace the example realm.
The relay range matches the published UDP ports.

```yaml
services:
    coturn:
        environment:
            TURN_REALM: turn.example.com
            TURN_AUTH_SECRET_FILE: /run/secrets/turn_shared_secret
            TURN_TLS_CERT_FILE: /etc/coturn/certs/fullchain.pem
            TURN_TLS_KEY_FILE: /etc/coturn/certs/privkey.pem
            TURN_MIN_PORT: "49160"
            TURN_MAX_PORT: "49200"
```

## Health and shutdown

The API exposes `/healthz` for liveness. Its `/readyz` checks PostgreSQL,
Valkey and, when configured, a Python worker with runtime and media support.
Test a call with a carrier separately to verify SIP and audio delivery.

Use the [setup shell function](README.md#start-and-check) to inspect logs or stop
the stack while keeping named volumes.

```sh
kegryn_compose logs --tail 100 server runtime
kegryn_compose down
```
