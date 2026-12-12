# Kegryn Compose deployment

This Compose stack provides the Kegryn API, data services, SIP signaling, and
media relay. Container topology and internal ports use fixed defaults; only
deployment-specific values belong in the repository-root environment file.

## Configure

From the repository root:

```sh
cp .env.example .env
```

Set `POSTGRES_PASSWORD` and `ENCRYPTION_KEY`. Configure the [voice files](#voice-deployment) before starting the stack.
Set the advertised public address variables only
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

Compose creates a private CA and separate certificates for the Go client,
Python listener, and Python health probe on first startup. Both services
wait until the certificates are ready. The services use the certificate
volumes at `/run/kegryn/runtime-tls` and the internal address `runtime:8090`
with no runtime TLS environment variables.

The `runtime-pki` service stores the CA key in its own persistent volume.
Go and Python mount their respective credential volumes read-only.
The issuer checks every hour and renews 90-day service certificates when
30 days of validity remain. It renews the CA certificate under the same
signing key before expiry. New TLS connections pick up renewed credentials
without a service restart.

Keep the certificate volumes across restarts and upgrades. The CA volume
holds the signing identity for the deployment. If it is lost, replacing the
CA requires resetting all three runtime certificate volumes together.

The Python health probe and Go's `/readyz` verify the status RPC over mTLS.
Voice readiness also requires the voice pipeline and media bridge.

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

## Voice deployment

The [Compose stack](docker.yaml) includes voice signaling and media processing.
Supply absolute paths in `SILERO_VAD_FILE` and
`RUNTIME_PROVIDERS_FILE` readable by UID 10001. For managed credentials,
mount an empty JSON object (`{}`). Legacy versions use a file mapping
organization UUID → provider → credential reference → key. Keep this file
outside the checkout. Set `RTPENGINE_ADVERTISED_IP` to the public media IP.
Use `RUNTIME_ENDPOINTS` for a comma-separated list of individually addressable
worker names on port 8090. Each must resolve on the private control and voice
media networks. A new worker boot has its own ID. Sessions stay on their
original boot and expire if it stops renewing. Set `RUNTIME_MAX_SESSIONS`
on each worker to limit admission. The default is 128, pending load testing.

### Why voice-signaling runs separately

The [voice-signaling command](../../server/cmd/voice-signaling/main.go) starts
a SIP endpoint on UDP 127.0.0.1:5070 in the OpenSIPS network namespace.
Running it there lets OpenSIPS forward authenticated INVITEs without
publishing another SIP port. The main Go server runs in a different
network namespace and owns admission, authorization and persistence.

The adapter sends the offer and dialog events to Go over mTLS. It returns
the Python worker’s media address in the SDP answer. RTPengine exchanges
audio directly with Python. The adapter never handles audio packets.

### Routing an inbound call

Configure an active inbound trunk with PCMU and a voice-enabled E.164 number.
Apply migrations through 025 and deploy the updated worker before provisioning.
For databases with the previous runtime migrations, follow the
[Atlas cutover guide](../../server/upgrades/README.md) first.
Use the following endpoints under `/v1` in the same organization.
GET `/providers` lists the supported STT, LLM and TTS roles for each provider.

1. As an owner or admin, POST `/provider-credentials` with `name`, `provider` and `api_key`.
   Use the returned UUID as `credential_id` for each matching stage. Go encrypts the
   key at rest and sends it to the selected worker over mTLS.
2. POST `/agents` with `name`, then POST `/agents/{id}/versions` with
   `instructions` and `model_configuration`. Each of `stt`, `llm` and `tts`
   requires `provider`, `model` and `credential_id`. All three bindings are
   published atomically.
3. PUT `/numbers/{id}/agent` with `agent_version_id`. GET inspects the pin
   and DELETE removes it. Publishing another version leaves the pin unchanged.
   To rotate keys, publish and repin before deleting the old credential.
   Revocation erases the key and blocks new admissions. Existing calls
   retain their clients.

GET `/sessions/{id}` returns the current generation. POST that `generation`
to `/sessions/{id}/stop` for immediate media termination. The worker publishes
`kegryn.event.runtime.session.<state>` and `kegryn.event.runtime.usage.recorded`
through the PostgreSQL outbox. Deduplicate by event ID. Usage measures elapsed
session time in milliseconds, with zero for sessions that never activated.

OpenSIPS anchors the authenticated trunk offer through RTPengine. The
adapter uses the dedicated `runtime_media_tls` identity on `server:8091`.
Go checks DID ownership and trunk limits before accepting the offer.
An ACK activates the persisted call. BYE ends it. A lost signaling heartbeat
expires after 20 seconds and a lost runtime lease after 30 seconds.
The private leg uses 20 ms mono 8 kHz PCMU. The only built-in tool is
`call_status` with operation `read` and empty arguments. PostgreSQL checks
the binding and call state on the authorization and execution paths.

The Compose health probe measures transport availability. Voice status
remains unconfigured until a worker has composed an agent. Validate the
actual OpenSIPS and RTPengine deployment with a test carrier before routing
customer traffic.

### Deploying the audio runtime

Mount `silero_vad/data/silero_vad.onnx` from the **silero-vad 6.3** wheel
using `SILERO_VAD_FILE` in Compose or `SILERO_VAD_MODEL` directly. The
expected SHA-256 is
`f6f4407b41e05e277e7f5cfd9b9ae957b1dfe763c6076a934734c0b448e09b31`.
Startup verifies the bytes before loading them and runs a silent window at
both supported rates. A checksum or inference failure stops media startup.
Model upgrades require reviewing and changing the pin in [vad.py](../../runtime/audio/vad.py).

| Environment variable | Default | Behavior |
| --- | --- | --- |
| `RUNTIME_INPUT_RATE` | 8000 | Native PCMU rate for VAD and STT. Select 16000 for a provider requiring 16 kHz PCM. |
| `RUNTIME_SOXR_QUALITY` | HQ | Input conversion only. Accepts QQ, LQ, MQ, HQ, VHQ. |
| `RUNTIME_VAD_CONCURRENCY` | 4 | Concurrent ONNX batches per process, from 1 to 64. |
| `RUNTIME_PRIVACY_CONCURRENCY` | 2 | Dedicated Presidio threads and isolated analyzer pairs, from 1 to 8. Each pair loads a spaCy model. |

Remove the obsolete `RUNTIME_WORKERS` setting. The runtime uses asyncio
for per-call concurrency. Start the gRPC service with
`python -m runtime.bridge.service` and add `--probe` for the health check.

### Building the runtime image

Build the runtime container from the repository root.

```sh
docker build -f runtime/Dockerfile -t kegryn/runtime .
```

If your build uses an HTTPS proxy with a custom CA, add
`--secret id=ca_bundle,src=/path/to/combined-ca-bundle.pem` to the Docker command.
