#!/bin/sh
set -eu
umask 077

# These addresses are part of the fixed Compose network topology.
control_address=172.30.4.20
media_address=172.30.5.10
listen_ng="$control_address:2223"
port_min=30000
port_max=39999

interface="internal/$media_address;external/$media_address"
if [ -n "${RTPENGINE_ADVERTISED_IP:-}" ]; then
    case "$RTPENGINE_ADVERTISED_IP" in
        *[!A-Fa-f0-9:./]*|"")
            echo "RTPENGINE_ADVERTISED_IP must be an IP address" >&2
            exit 64
            ;;
    esac
    interface="$interface!${RTPENGINE_ADVERTISED_IP}"
fi

runtime_config="$(mktemp /tmp/rtpengine.XXXXXX.conf)"
chmod 0600 "$runtime_config"
cat /etc/rtpengine/rtpengine.conf > "$runtime_config"
printf '\ninterface = %s\nlisten-ng = %s\nport-min = %s\nport-max = %s\n' \
    "$interface" "$listen_ng" "$port_min" "$port_max" >> "$runtime_config"

exec rtpengine --config-file="$runtime_config"
