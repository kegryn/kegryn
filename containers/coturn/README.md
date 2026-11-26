# Coturn container

Kegryn's Coturn image provides a TURN server with REST-style shared-secret
authentication. It is intentionally separate from the main Compose stack until
the telephony network topology and public media addressing are defined.

## Build

From the repository root:

```sh
docker build -t kegryn/coturn:local ./containers/coturn
```

The base image is pinned to the Coturn `4.19.2-r0-debian` release. Override
`COTURN_IMAGE_TAG` only when deliberately upgrading the Coturn image.

## Runtime configuration

Required:

- `TURN_REALM`: DNS-style realm used for TURN authentication.
- One of `TURN_SHARED_SECRET` or `TURN_SHARED_SECRET_FILE`: secret used by
  Coturn's time-limited credential mechanism. Prefer a mounted secret file.

Optional:

- `TURN_EXTERNAL_IP`: public/private address mapping when the server is behind
  NAT. Use Coturn's supported `external-ip` format.
- `TURN_MIN_PORT` / `TURN_MAX_PORT`: UDP relay range; defaults to
  `49160`–`49200`.
- `TURN_TLS_CERT_FILE` and `TURN_TLS_KEY_FILE`: provide both to enable the
  TLS listener. The certificate and key must be readable inside the container.
- `TURN_TLS_PORT`: TLS listener port; defaults to `5349`.

Without TLS certificate/key paths, the entrypoint explicitly disables TLS.
With both paths configured, it enables the TLS listener. Mount certificate
material read-only and rotate it through the deployment's secret mechanism.

The entrypoint writes a mode-0600 runtime configuration inside a private
temporary directory so the shared secret is not exposed in the process argument
list. Do not put production secrets in image build arguments or commit them to
the repository.

## Network

The default listeners are:

- `3478/udp` and `3478/tcp` for STUN/TURN.
- `5349/tcp` when TLS is enabled.
- `49160-49200/udp` for relayed media.

Publish the complete configured relay range, not only the listener ports. The
Dockerfile's `EXPOSE` declarations are documentation; deployment networking
must publish or route these ports explicitly.

## Security and deployment status

The configuration enables shared-secret authentication and blocks multicast
peer destinations. Coturn denies loopback peers by default; the unsupported
`no-loopback-peers` directive is intentionally not used. TLS remains opt-in
because certificate provisioning is deployment-specific.

Do not expose this baseline publicly until external addressing, firewall rules,
rate limits, TLS certificate delivery, and production secret rotation have
been reviewed. Compose wiring, production networking, and automated image-build
CI remain outside this container implementation.
