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

Required:

- `SIP_DOMAIN`: DNS-style SIP domain this proxy serves.

RTPengine is discovered through the Compose service name at the fixed endpoint
`udp:rtpengine:2223`; no environment variable is needed for that internal
connection.

The entrypoint validates the domain, renders a runtime configuration, validates
it with `opensips -C`, and starts OpenSIPS in the foreground.

## Network and security

- SIP signaling listens on `5060/udp` and `5060/tcp`.
- RTPengine NG control is outbound UDP on the private SIP-control network.
- Media packets are relayed by RTPengine, not OpenSIPS.

The NG protocol is unauthenticated; network isolation is mandatory. The initial
profile is not a registrar and does not configure SIP authentication, tenant
authorization, rate limiting, TLS/WSS, NAT traversal policy, topology hiding,
or production dispatcher/failover logic. Do not expose it as a public
multi-tenant SIP edge until those controls and trust boundaries are implemented.
