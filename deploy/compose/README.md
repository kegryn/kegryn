# Kegryn Compose deployment

This Compose stack provides the Kegryn API, data services, SIP signaling, and
media relay. Container topology and internal ports use fixed defaults; only
deployment-specific values belong in the repository-root environment file.

## Configure

From the repository root:

```sh
cp .env.example .env
```

Set `POSTGRES_PASSWORD` and `ENCRYPTION_KEY`. Set the advertised public address variables only
when the host is behind NAT or the media services need an explicit public
address:

- `RTPENGINE_ADVERTISED_IP`: public address advertised by RTPengine.
- `TURN_EXTERNAL_IP`: Coturn external address or Coturn-supported
  public/private address mapping.

Kegryn is Bring Your Own Carrier (BYOC), so carrier SIP domains are customer-
specific and are not deployment-wide environment variables. This initial
OpenSIPS profile does not perform tenant or carrier lookup; that routing layer
will be added with the BYOC data model. OpenSIPS remains bound to host loopback
until SIP authentication, tenant admission, and carrier routing are implemented.

Create the Coturn shared secret file:

```sh
install -d -m 700 deploy/compose/secrets
openssl rand -hex 32 > deploy/compose/secrets/turn_shared_secret
chmod 444 deploy/compose/secrets/turn_shared_secret
```

Compose mounts the file into Coturn and the Go server at
`/run/secrets/turn_shared_secret`. Keep the host directory private. The file
is readable by both container users through their individual mounts and must
stay out of version control.

Optional Coturn TLS certificates can be mounted at:

- `deploy/compose/certs/coturn/tls.crt`
- `deploy/compose/certs/coturn/tls.key`

When both files exist, Coturn enables its TLS listener on TCP 5349. Without
both files, TLS is disabled. Provision and renew certificates outside the
container.

## Python runtime certificates

Provision a CA dedicated to this connection and place the following files
under `deploy/compose/secrets/runtime-mtls/`:

| File | Purpose |
| --- | --- |
| `ca.crt` | CA certificate used by both services |
| `server.crt`, `server.key` | Python listener. Use DNS SAN `runtime` and the `serverAuth` extended key usage. |
| `client.crt`, `client.key` | Go client. Use the `clientAuth` extended key usage. |
| `probe.crt`, `probe.key` | Python container health probe. Use the `clientAuth` extended key usage. |

Use PEM files and keep the CA private key outside the deployment. Keep
the secrets directory accessible only to the deployment operator and Docker.
Compose mounts each file read-only. Set ownership and permissions so that
the corresponding non-root container user can read the mounted file. For a
local deployment with a mode-0700 parent directory, mode 0444 on the
individual mounted files lets both containers read their assigned secrets
without opening the host directory to other users.

After replacing certificates, recreate the Go server and Python runtime
containers so they reload the files. The runtime's Compose health check and
Go's `/readyz` verify the status RPC over mTLS. Voice readiness additionally
requires the voice pipeline and media bridge.

## Start

```sh
docker compose --env-file .env \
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
| Python runtime gRPC | TCP 8090 | Private runtime-control network only |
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
- `runtime_control`: private Go-to-Python gRPC path.
- `sip_control`: OpenSIPS and RTPengine NG control.
- `media`: RTPengine and Coturn media traffic.

PostgreSQL, Valkey, and NATS have no published host ports. Do not expose
OpenSIPS publicly until SIP authentication, tenant admission, carrier routing,
and the associated trust boundaries are implemented.

## Recording storage

Provide an existing private S3-compatible bucket for each organization that uses
recording uploads. Both the API and worker use the organization's configured
endpoint. The deployment does not create buckets.

Send storage requests to Go at `/v1/storage` or through the Console BFF at
`/api/v1/storage`. For browser sessions, include the `X-Organization-ID` header.
Storage writes require an organization admin or owner, or an organization token
with the `storage:write` scope.

1. Create a destination with `POST /storage`. Supply `name`, `endpoint_url`,
   `bucket`, `access_key_id` and `secret_access_key`. The optional `region`
   defaults to `us-east-1`. Set `use_path_style` if the provider requires it,
   and use `object_prefix` to place the organization's files within a shared
   bucket.
2. Kegryn verifies put, get, and delete access before creating the destination
   and making it active. Grant those operations under
   `[object_prefix/]organizations/{organization_id}/recordings/`.
3. Use `GET /storage` or `GET /storage/{id}` to view destination metadata.
   Call `POST /storage/{id}/test` to recheck the saved credentials without
   changing the destination's status.
4. Send both `access_key_id` and `secret_access_key` to
   `PUT /storage/{id}/credentials` to verify and rotate the key pair in place.
   Use the original destination ID even if the destination has been retired.
   To change the endpoint, bucket, or prefix, create a new destination.

The endpoint must be a public HTTPS origin reachable by the API and worker.
Use a DNS name that works with the provider's TLS certificate and bucket
addressing mode. Choose the provider's signing region. Bucket versioning and
lifecycle policies remain under the bucket owner's control.

Creating a new verified destination retires the previous one. A recording keeps the destination
assigned on its first upload, so the retired bucket and its credentials must
remain available for playback, deletion, and retries. Uploads without an active
destination follow the worker's existing retry policy.

The migration sequence places storage at version 014 and recordings at 015.
This layout is for fresh databases. Databases that already applied version 014
or later need a separate forward migration and an explicit backfill of existing
recording destinations before switching to this deployment.
