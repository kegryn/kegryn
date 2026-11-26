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

- `RTPENGINE_INTERFACE`: RTPengine media interface declaration; defaults to
  `any` for local development only. Production deployments should configure
  named interfaces and explicit local/advertised addresses.
- `RTPENGINE_LISTEN_NG`: NG control listener in `address:port` format;
  defaults to `0.0.0.0:2223` so OpenSIPS can reach it over a private container
  network.
- `RTPENGINE_PORT_MIN`: first UDP media port; defaults to `30000`.
- `RTPENGINE_PORT_MAX`: last UDP media port; defaults to `39999`.

For a deployment with separate private control/media reachability and public
media advertisement, configure RTPengine's named interface syntax, for example:

```sh
RTPENGINE_INTERFACE='internal/10.20.0.12;external/10.20.0.12!203.0.113.12'
RTPENGINE_LISTEN_NG='10.20.0.12:2223'
```

Replace the example addresses with the container's actual reachable private
address and the public address routed to it. The exact interface mapping must
match the network/NAT design; do not copy example addresses into deployment
configuration. The entrypoint validates the listener, media interface string,
and port ranges before writing a mode-0600 runtime configuration.

## Network and trust boundary

- `2223/udp`: RTPengine NG control protocol. Keep this on a trusted private
  network shared with OpenSIPS; do not publish it to the public internet.
- `30000-39999/udp`: media relay range. Publish/route the complete configured
  range and keep it consistent with `RTPENGINE_PORT_MIN` and
  `RTPENGINE_PORT_MAX`.

The NG control protocol is not authenticated by this container configuration.
Network isolation is mandatory. Bind the NG listener to the private interface
where the deployment can do so.

## Forwarding mode and privileges

This image starts in userspace forwarding mode (`table = -1`) and runs as an
unprivileged user. It does not load or require the RTPengine kernel module,
host networking, or additional Linux capabilities. This is a conservative
baseline for development and initial integration; benchmark it under expected
media load before production use.

Compose wiring, TLS/SRTP policy, production NAT rules, capacity testing, and
automated image-build CI remain outside this container implementation.
