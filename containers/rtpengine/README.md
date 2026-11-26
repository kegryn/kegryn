# RTPengine container

Kegryn's RTPengine image builds the userspace RTP/media proxy from a pinned
Sipwise RTPengine commit on Debian Trixie. The image is intentionally separate
from the main Compose stack until the signaling and media network topology is
defined.

## Build

From the repository root:

```sh
docker build -t kegryn/rtpengine:local ./containers/rtpengine
```

The source is pinned to upstream commit
`2725b6276e3df9801a6c0e8a7acba6dc2420f833` (release tag
`mr26.0.1.29`). Update the commit deliberately when upgrading RTPengine.

## Runtime configuration

Optional environment variables:

- `RTPENGINE_INTERFACE`: media interface declaration; defaults to `any`.
  Configure explicit local/advertised address mappings for NAT deployments.
  Multiple named interfaces can be separated with semicolons; use RTPengine's
  `local!advertised` form when a single interface is behind NAT.
- `RTPENGINE_LISTEN_NG`: NG control listener; defaults to
  `0.0.0.0:2223` for access from peer containers on the private Docker network.
- `RTPENGINE_PORT_MIN`: first UDP media port; defaults to `30000`.
- `RTPENGINE_PORT_MAX`: last UDP media port; defaults to `39999`.

The entrypoint validates values and writes a private runtime configuration
under `/run/rtpengine`. The daemon runs in the foreground and logs to stderr.

## Network

- `2223/udp`: RTPengine NG control protocol. Keep this on a trusted private
  network shared with OpenSIPS; do not publish it to the public internet.
- `30000-39999/udp`: media relay range. Publish/route the complete configured
  range and make it consistent with `RTPENGINE_PORT_MIN` and
  `RTPENGINE_PORT_MAX`.

The NG control protocol is not authenticated by this container configuration.
Network isolation is therefore mandatory.

## Forwarding mode and privileges

This image starts in userspace forwarding mode (`table = -1`) and runs as an
unprivileged user. It does not load or require the RTPengine kernel module,
host networking, or additional Linux capabilities. This is a conservative
baseline for development and initial integration; benchmark it under expected
media load before production use.

## Addressing and production deployment

The default `interface = any` is suitable only as a starting point. For a
real deployment, configure RTPengine's interface declaration to match the
container's reachable local address and the address advertised to remote media
peers. If the service is behind NAT, configure the correct advertised address
mapping and firewall/NAT forwarding for the full UDP media range.

Compose wiring, OpenSIPS integration, TLS/SRTP policy, production NAT rules,
capacity testing, and automated image-build CI are intentionally outside this
container-only change.
