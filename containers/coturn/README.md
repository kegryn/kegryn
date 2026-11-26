# Coturn container

Kegryn's Coturn image provides TURN with REST-style shared-secret
authentication.

## Build

From the repository root:

```sh
docker build -t kegryn/coturn:local ./containers/coturn
```

The base image is pinned to Coturn `4.19.2-r0-debian`.

## Runtime configuration

The container has fixed defaults:

- TURN/STUN listener: `3478/udp` and `3478/tcp`.
- UDP relay range: `49160-49200`.
- Authentication realm: `kegryn`, a platform-scoped TURN realm unrelated
  to customer/carrier SIP domains.
- TLS listener: `5349/tcp`, enabled when the standard certificate pair is
  mounted at `/etc/coturn/certs/tls.crt` and
  `/etc/coturn/certs/tls.key`.

Required:

- Secret mounted at `/run/secrets/turn_shared_secret`.

Optional:

- `TURN_EXTERNAL_IP`: Coturn's external address or NAT mapping when deployed
  behind NAT.

The entrypoint writes a mode-0600 runtime configuration inside a private
temporary directory. The shared secret is read from the mounted secret file;
do not put production secrets in environment variables, image build arguments,
or source control.

## Network and security

Publish the complete relay range as well as the listener ports. The Dockerfile's
`EXPOSE` declarations are documentation; deployment networking must publish
or route these ports explicitly.

Shared-secret authentication is enabled and multicast peer destinations are
blocked. Coturn denies loopback peers by default. TLS is enabled only when a
readable certificate/key pair is mounted.

Review external addressing, firewall rules, TLS certificate delivery, and
production secret rotation before public deployment.
