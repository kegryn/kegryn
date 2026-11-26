#!/bin/sh
set -eu
umask 077

: "${SIP_DOMAIN:?SIP_DOMAIN must be set}"

case "$SIP_DOMAIN" in
    ""|*[!A-Za-z0-9.-]*|.*|*.|*..*)
        echo "SIP_DOMAIN must be a valid DNS-style domain" >&2
        exit 64
        ;;
esac

rtpengine_ng="${RTPENGINE_NG:-udp:rtpengine:2223}"
case "$rtpengine_ng" in
    udp:*:[0-9]*)
        ;;
    *)
        echo "RTPENGINE_NG must use udp:host:port format" >&2
        exit 64
        ;;
esac
case "$rtpengine_ng" in
    *[!A-Za-z0-9_.:-]*)
        echo "RTPENGINE_NG contains unsupported characters" >&2
        exit 64
        ;;
esac

runtime_config="$(mktemp /tmp/opensips.XXXXXX.cfg)"
trap 'rm -f "$runtime_config"' EXIT HUP INT TERM
sed \
    -e "s|@SIP_DOMAIN@|$SIP_DOMAIN|g" \
    -e "s|@RTPENGINE_NG@|$rtpengine_ng|g" \
    /etc/opensips/opensips.cfg > "$runtime_config"

opensips -C -f "$runtime_config"
exec opensips -F -f "$runtime_config"
