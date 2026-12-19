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

## Private gRPC credentials

Generate three independent values with `openssl rand -hex 32` and supply them
through the Compose environment. Keep them out of source control and logs.

| Variable | Caller | Receiver |
| --- | --- | --- |
| `RUNTIME_SERVICE_TOKEN` | API | Python worker |
| `CONTROL_PLANE_SERVICE_TOKEN` | Python worker | API |
| `MEDIA_SERVICE_TOKEN` | Signaling adapter | API |

Drain calls and recreate the affected services together when rotating a token.
The private bridges carry plaintext bearer tokens and provider credentials.
Use only on one trusted Docker host. Keep untrusted containers off both
control networks and use encrypted transport for any cross-host deployment.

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

## Observability

Set a unique `GRAFANA_PASSWORD` in `.env`. Use the same Compose files for
startup, upgrades and shutdown so that the monitoring services remain part
of the project. From the repository root with the Coturn override in place, run

```sh
monitored_compose() {
  docker compose --env-file .env -f deploy/compose/docker.yaml -f turn.local.yaml \
    -f deploy/compose/observability.yaml "$@"
}

monitored_compose config --quiet
monitored_compose up -d --build
monitored_compose ps
monitored_compose exec prometheus promtool check ready
monitored_compose exec prometheus promtool query instant http://localhost:9090 \
  'up{job=~"kegryn|collection"}'
```

Allow two scrape intervals (30 seconds). Expect a value of 1 for the API,
worker, runtime, Alloy, Loki, Tempo, Grafana and Alertmanager. Check API
readiness separately with `monitored_compose exec server wget -qO- http://127.0.0.1:8080/readyz`.

Open [Grafana](http://127.0.0.1:3000/d/overview) on the Docker host or use
an SSH tunnel. In Explore, query Loki with `{job="kegryn"}` and follow a
sampled request's trace ID into Tempo. Docker forwards logs over UDP on
loopback, so delivery is best effort. Check the host's free disk space.
Prometheus retains 15 days of metrics and Loki and Tempo retain seven days
of logs and traces on local volumes. Retention does not cap disk usage.

### Alerts and notifications

Grafana exposes the Prometheus rules and Alertmanager. The default receiver
keeps alerts local. To enable external notifications, put the full HTTPS
URL of an Alertmanager-compatible receiver in
`deploy/compose/secrets/alert_webhook`. Keep this directory private and
ensure the container user can read the file. Add `-f deploy/compose/notifications.yaml`
after the observability overlay in `monitored_compose` and run

```sh
monitored_compose config --quiet
monitored_compose up -d --force-recreate alertmanager
monitored_compose exec alertmanager amtool --alertmanager.url=http://localhost:9093 alert query
```

Verify firing and resolved delivery in staging before relying on paging.
Keep an independent uptime check for the host and notification path.
An outage of Prometheus or Alertmanager can prevent its own alerts from arriving.

| Signal | First checks |
| --- | --- |
| Missing target | Compare `monitored_compose ps` with the scrape query. Check network membership and service logs. |
| API or authorization errors | Compare route status and tool operation outcomes. Inspect database and signing spans. Policy denials are excluded from the failure alert. |
| Delivery or provider errors | Check the failing channel or voice stage, upstream availability and quotas. |
| Playout gaps or stalled runtime | Compare late packets, loop lag and CPU load. A playout gap records inserted silence and can have several causes. |

Tune [alert thresholds](../observability/prometheus/alerts/kegryn.yml) against
normal traffic. Run `make observability-check` with Python 3 and the
`promtool`, `amtool` and `alloy` versions from the
[overlay](observability.yaml) on PATH. Recreate the changed monitoring
services after validation and repeat the scrape check. To roll back, restore
the previous configuration and recreate those services without deleting volumes.
