#!/bin/sh
set -eu

: "${TURN_REALM:?TURN_REALM must be set}"
: "${TURN_SHARED_SECRET:?TURN_SHARED_SECRET must be set}"

case "$TURN_REALM" in
    *[!A-Za-z0-9._:-]*)
        echo "TURN_REALM contains unsupported characters" >&2
        exit 64
        ;;
esac

set -- --realm="$TURN_REALM" --static-auth-secret="$TURN_SHARED_SECRET"

if [ -n "${TURN_EXTERNAL_IP:-}" ]; then
    set -- "$@" --external-ip="$TURN_EXTERNAL_IP"
fi

if [ -n "${TURN_MIN_PORT:-}" ]; then
    set -- "$@" --min-port="$TURN_MIN_PORT"
fi

if [ -n "${TURN_MAX_PORT:-}" ]; then
    set -- "$@" --max-port="$TURN_MAX_PORT"
fi

exec turnserver --no-config -c /etc/coturn/turnserver.conf "$@"
