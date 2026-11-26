# RTPengine container

Kegryn's RTPengine image builds the userspace media proxy from a pinned Sipwise
RTPengine commit on Debian Trixie.

## Build

From the repository root:

```sh
docker build -t kegryn/rtpengine:local ./containers/rtpengine
```

The source is pinned to upstream commit
`2725b6276e3df9801a6c0e8a7acba6dc2420f833` (release tag
`mr26.0.1.29`). Update the commit deliberately when upgrading RTPengine.

## Runtime configuration

The container fixes its private network topology and ports:

- NG control: `172.30.4.20:2223/udp`, reachable only on the SIP-control
  network.
- Media interface: `172.30.5.10`.
- UDP media range: `30000-39999`.

Optional:

- `RTPENGINE_ADVERTISED_IP`: public address advertised for the external media
  interface when the host uses NAT or a public address different from the
  container address.

The entrypoint configures internal/external RTPengine interfaces and writes a
mode-0600 runtime configuration. The advertised address must be routed to this
instance and match the host firewall/NAT configuration.

## Network and privileges

Keep NG control on the trusted private network shared with OpenSIPS; never
publish port 2223. Publish/route the complete UDP media range.

The image uses userspace forwarding mode (`table = -1`) and runs as an
unprivileged user. It does not require the host RTPengine kernel module or
additional Linux capabilities. Benchmark under expected media load before
production use.

The NG control protocol is unauthenticated; network isolation is mandatory.
