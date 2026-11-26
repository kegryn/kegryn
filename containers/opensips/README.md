# OpenSIPS container

Kegryn's OpenSIPS image provides a minimal SIP proxy based on the official
OpenSIPS 3.6 release packages for Debian Trixie. Its initial routing profile
supports SIP OPTIONS, INVITE, in-dialog requests, and RTPengine SDP offer/answer
relay. It is a starting point for the Kegryn signaling plane, not a complete
registrar, authentication service, or production SIP edge.

## Build

From the repository root:

```sh
docker build -t kegryn/opensips:local ./containers/opensips
```

The image installs OpenSIPS 3.6 and the matching RTPengine module from the
official OpenSIPS APT repository. The major/minor release line and Debian
release can be overridden with the `OPENSIPS_VERSION`, `OPENSIPS_BUILD`, and
`DEBIAN_RELEASE` build arguments. For reproducible production builds, pin the
exact package revision or image digest after validating the selected package
repository snapshot.

## Runtime configuration

Required:

- `SIP_DOMAIN`: SIP domain this proxy is configured to serve.

Optional:

- `RTPENGINE_NG`: RTPengine NG control endpoint in `udp:host:port` format;
  defaults to `udp:rtpengine:2223`.

The entrypoint validates the inputs, renders a private runtime configuration,
runs OpenSIPS configuration validation, and then starts OpenSIPS in the
foreground.

## Network

- `5060/udp` and `5060/tcp`: SIP signaling listeners.
- RTPengine NG control: outbound UDP to the configured `RTPENGINE_NG`
  endpoint. Keep this on a trusted private network.
- Media packets are relayed by RTPengine, not OpenSIPS. Configure and expose
  RTPengine's media port range and advertised addresses independently.

## Routing profile and security limitations

- Requests are accepted only when the Request-URI domain matches
  `SIP_DOMAIN`; other domains receive a relay-forbidden response.
- The profile is not a registrar and does not load user-location or database
  modules.
- SIP authentication, tenant authorization, rate limiting, TLS/WSS, NAT
  traversal policy, topology hiding, and production dispatcher/failover logic
  are not configured.
- Do not expose this image as a public multi-tenant SIP edge until those
  controls and the actual SIP trust boundary have been implemented.
- The RTPengine NG protocol is unauthenticated in this deployment; network
  isolation is mandatory.

Compose wiring, domain provisioning, tenant-aware routing, TLS, production
observability, and end-to-end SIP/media tests are intentionally outside this
container-only change.
