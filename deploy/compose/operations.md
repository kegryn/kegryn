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
| `RUNTIME_TOKEN` | API | Python worker |
| `SERVER_TOKEN` | Python worker | API |
| `MEDIA_TOKEN` | Signaling adapter | API |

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

## Single-machine deployment

Use Linux with Docker Compose 2.24.4 or newer, cgroup v2 and enforced CPU,
memory and swap limits. Check `docker info` for resource warnings. Run the
planner directly on the host. It reserves three logical CPUs and 7 GiB
for Linux and the base services, plus one CPU and 3.5 GiB for monitoring.
Each worker gets a one-CPU ceiling and 1.5 GiB. These are budgets, not
dedicated cores. The planner caps the count at 100 for private addressing.
The other services share CPU time. Leave disk space for PostgreSQL, up to
24 GiB of JetStream data, Valkey persistence, logs, telemetry and backups.

With the monitoring overlay enabled and the setup prerequisites in place,
generate the host file before starting the project.

```sh
python3 deploy/compose/host.py --monitoring --workers 2 > host.local.yaml.new &&
  mv host.local.yaml.new host.local.yaml
host_compose() {
  docker compose --env-file .env -f deploy/compose/docker.yaml -f turn.local.yaml \
    -f deploy/compose/observability.yaml -f host.local.yaml "$@"
}
host_compose config -q
host_compose up -d --build
host_compose ps
host_compose exec prometheus promtool query instant http://localhost:9090 \
  'up{component="runtime"}'
```

Omit both `--monitoring` and the observability file for the base stack.
The optional worker count is an upper bound. Keep the same files for every
operation. Each worker has a private control alias and a separate session
budget. The generated endpoint list overrides `RUNTIME_ENDPOINTS`.
Avoid Compose replica scaling since it would share a single control alias.
Before removing workers, suspend new traffic, wait for active calls to end
and stop the old topology. Recreate the project with the new file.

At 90% host CPU or memory pressure, workers pause new admissions. Memory
pressure uses the higher of host RAM usage excluding available memory and
container working set relative to its limit. Recovery requires three healthy
samples including CPU below 70% and memory below 80%. Inspect
`runtime_host_cpu_percent`, `runtime_memory_pressure_percent` and
`runtime_admission_paused`. A blocked Python loop exits after a missed
60-second watchdog deadline so Docker can restart the process. This can
interrupt calls. Control-plane outages use reconnect backoff. Docker health
failures alone do not restart containers.

## PostgreSQL backups

The optional systemd timer assumes a root-owned, trusted checkout and
environment file under `/opt/kegryn`, a system Docker daemon, and the
default Compose project and bundled PostgreSQL service. Review paths before
installing. Use a private encrypted filesystem for backups. These archives
contain sensitive database records. Audio remains in customer storage.

```sh
sudo install -d -m 700 /var/backups/kegryn
sudo install -m 644 deploy/compose/kegryn-backup.{service,timer} /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl start kegryn-backup.service
sudo systemctl enable --now kegryn-backup.timer
sudo systemctl list-timers kegryn-backup.timer
```

The job publishes a mode-0600 custom archive after reading it through
`pg_restore`. It prunes matching archives older than seven full days after
success. Monitor failed units and archive age. Keep independent encrypted
off-machine copies and escrow the encryption keys and configuration separately.
A local archive alone cannot recover a lost machine. The job excludes
cluster roles, Valkey, JetStream and externally configured databases.

For a restore drill, point the shell function at an isolated recovery stack
with the same PostgreSQL version and role. Use a fresh database name and
set `ARCHIVE` to the chosen archive. Never direct the drill at production.

```sh
host_compose exec -T postgres sh -ec 'createdb -U "$POSTGRES_USER" kegryn_restore'
host_compose exec -T postgres sh -ec \
  'pg_restore --single-transaction --exit-on-error -U "$POSTGRES_USER" -d kegryn_restore' < "$ARCHIVE"
host_compose exec -T postgres sh -ec \
  'psql -X -U "$POSTGRES_USER" -d kegryn_restore -c "SELECT count(*) FROM outbox_events"'
```

Verify application reads and reconcile queued work and billing before cutover.
