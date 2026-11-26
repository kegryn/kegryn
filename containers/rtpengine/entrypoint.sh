#!/bin/sh
set -eu
umask 077

interface="${RTPENGINE_INTERFACE:-any}"
listen_ng="${RTPENGINE_LISTEN_NG:-0.0.0.0:2223}"
port_min="${RTPENGINE_PORT_MIN:-30000}"
port_max="${RTPENGINE_PORT_MAX:-39999}"

case "$interface" in
    ""|*[!A-Za-z0-9_./:!\;-]*)
        echo "RTPENGINE_INTERFACE contains unsupported characters" >&2
        exit 64
        ;;
esac

case "$listen_ng" in
    *:*)
        ;;
    *)
        echo "RTPENGINE_LISTEN_NG must use address:port format" >&2
        exit 64
        ;;
esac
case "$listen_ng" in
    ""|*[!A-Za-z0-9_.:-]*)
        echo "RTPENGINE_LISTEN_NG contains unsupported characters" >&2
        exit 64
        ;;
esac
listen_ng_port="${listen_ng##*:}"
case "$listen_ng_port" in
    ""|*[!0-9]*)
        echo "RTPENGINE_LISTEN_NG port must be numeric" >&2
        exit 64
        ;;
esac
if [ "${#listen_ng_port}" -gt 5 ] || [ "$listen_ng_port" -lt 1 ] || [ "$listen_ng_port" -gt 65535 ]; then
    echo "RTPENGINE_LISTEN_NG port must be between 1 and 65535" >&2
    exit 64
fi

case "$port_min:$port_max" in
    *[!0-9:]*) 
        echo "RTPENGINE_PORT_MIN and RTPENGINE_PORT_MAX must be numeric" >&2
        exit 64
        ;;
esac

if [ "${#port_min}" -gt 5 ] || [ "${#port_max}" -gt 5 ] ||
   [ "$port_min" -lt 1 ] || [ "$port_max" -gt 65535 ] ||
   [ "$port_min" -gt "$port_max" ]; then
    echo "RTPengine media port range must be within 1-65535 and ordered" >&2
    exit 64
fi

runtime_config="$(mktemp /tmp/rtpengine.XXXXXX.conf)"
chmod 0600 "$runtime_config"
cat /etc/rtpengine/rtpengine.conf > "$runtime_config"
printf '\ninterface = %s\nlisten-ng = %s\nport-min = %s\nport-max = %s\n' \
    "$interface" "$listen_ng" "$port_min" "$port_max" >> "$runtime_config"

exec rtpengine --config-file="$runtime_config"
