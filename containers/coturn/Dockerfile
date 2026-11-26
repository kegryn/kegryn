ARG COTURN_IMAGE_TAG=4.19.2-r0-debian
FROM coturn/coturn:${COTURN_IMAGE_TAG}

COPY --chmod=0755 entrypoint.sh /usr/local/bin/kegryn-coturn-entrypoint
COPY turnserver.conf /etc/coturn/turnserver.conf

EXPOSE 3478/tcp 3478/udp 5349/tcp 49160-49200/udp

ENTRYPOINT ["/usr/local/bin/kegryn-coturn-entrypoint"]
