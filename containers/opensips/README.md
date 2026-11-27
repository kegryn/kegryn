# OpenSIPS container

Kegryn's OpenSIPS image provides a minimal SIP proxy based on the official
OpenSIPS 3.6 release packages for Debian Trixie. Its initial routing profile
supports SIP OPTIONS, INVITE, in-dialog requests, and RTPengine SDP offer/answer
relay. It is a starting point for Kegryn signaling, not a complete registrar,
authentication service, or production SIP edge.

## Build

From the repository root:

```sh
docker build -t kegryn/opensips:local ./containers/opensips
```

The image installs OpenSIPS 3.6 and its matching RTPengine module.

## Runtime configuration

No carrier SIP domain is required at startup. The profile does not assume a
global SIP domain and does not yet resolve tenants, trunks, or carrier
destinations. Initial requests are relayed using their SIP Request-URI. The
future BYOC routing layer will add tenant/trunk resolution and authorization
against the Kegryn data model.

RTPengine is discovered through the Compose service name at the fixed endpoint
`udp:rtpengine:2223`; no environment variable is needed for that internal
connection.

The entrypoint renders the internal RTPengine endpoint into the runtime
configuration, validates it with `opensips -C`, and starts OpenSIPS in the
foreground.

## Network and security

- SIP signaling listens on `5060/udp` and `5060/tcp`.
- RTPengine NG control is outbound UDP on the private SIP-control network.
- Media packets are relayed by RTPengine, not OpenSIPS.

The NG protocol is unauthenticated; network isolation is mandatory. This
initial profile does not configure SIP authentication, tenant authorization,
carrier/trunk routing, rate limiting, TLS/WSS, NAT traversal policy, topology
hiding, or production dispatcher/failover logic. Compose binds SIP to host
loopback. Do not expose this generic relay publicly or treat it as a
multi-tenant SIP edge until those controls and trust boundaries are implemented.
