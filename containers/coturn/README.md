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
- `TURN_MIN_PORT`: first UDP relay port; defaults to `49160`.
- `TURN_MAX_PORT`: last UDP relay port; defaults to `49200`.

The entrypoint writes the secret to a mode-0600 runtime configuration file so it
is not exposed in the process argument list. Do not put production secrets in
image build arguments or commit them to the repository.

## Network

The default listeners are:

- `3478/udp` and `3478/tcp` for STUN/TURN.
- `49160-49200/udp` for relayed media.

Publish the complete configured relay range, not only port 3478. The Dockerfile's
`EXPOSE` declarations are documentation; the deployment must publish or route
these ports explicitly.

## Security and deployment status

This initial configuration enables shared-secret authentication and blocks
loopback and multicast peer destinations. TLS/DTLS listeners are not configured.
Do not expose this baseline publicly until TLS policy, external addressing,
firewall rules, rate limits, and production secret delivery have been reviewed.

Compose wiring, production networking, and automated image-build CI are
intentionally outside this first container implementation.
