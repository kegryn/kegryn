ARG DEBIAN_RELEASE=trixie
ARG OPENSIPS_VERSION=3.6
ARG OPENSIPS_BUILD=releases

FROM debian:${DEBIAN_RELEASE}-slim

ENV DEBIAN_FRONTEND=noninteractive

ARG DEBIAN_RELEASE
ARG OPENSIPS_VERSION
ARG OPENSIPS_BUILD

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl gnupg \
    && curl -fsSL https://apt.opensips.org/opensips-org.gpg \
        -o /usr/share/keyrings/opensips-org.gpg \
    && printf 'deb [signed-by=/usr/share/keyrings/opensips-org.gpg] https://apt.opensips.org %s %s-%s\\n' \
        "$DEBIAN_RELEASE" "$OPENSIPS_VERSION" "$OPENSIPS_BUILD" \
        > /etc/apt/sources.list.d/opensips.list \
    && apt-get update \
    && apt-get install -y --no-install-recommends \
        opensips \
        opensips-rtpengine-module \
        opensips-http-modules \
    && apt-get purge -y --auto-remove curl gnupg \
    && rm -rf /var/lib/apt/lists/*

COPY opensips.cfg /etc/opensips/opensips.cfg
COPY --chmod=0755 entrypoint.sh /usr/local/bin/kegryn-opensips-entrypoint

EXPOSE 5060/udp 5060/tcp

USER opensips
ENTRYPOINT ["/usr/local/bin/kegryn-opensips-entrypoint"]
