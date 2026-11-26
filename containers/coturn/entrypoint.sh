#!/bin/sh
set -eu
umask 077

: "${TURN_REALM:?TURN_REALM must be set}"

if [ -n "${TURN_SHARED_SECRET_FILE:-}" ]; then
    TURN_SHARED_SECRET="$(cat "$TURN_SHARED_SECRET_FILE")"
else
    : "${TURN_SHARED_SECRET:?Set TURN_SHARED_SECRET or TURN_SHARED_SECRET_FILE}"
fi

case "$TURN_REALM" in
    *[!A-Za-z0-9._:-]*)
        echo "TURN_REALM contains unsupported characters" >&2
        exit 64
        ;;
esac

case "$TURN_SHARED_SECRET" in
    ""|*[!A-Za-z0-9._~+/=-]*)
        echo "TURN_SHARED_SECRET must be a non-empty token without whitespace" >&2
        exit 64
        ;;
esac

runtime_config="$(mktemp)"
cat /etc/coturn/turnserver.conf > "$runtime_config"
printf '\nrealm=%s\nstatic-auth-secret=%s\n' "$TURN_REALM" "$TURN_SHARED_SECRET" >> "$runtime_config"
unset TURN_SHARED_SECRET

if [ -n "${TURN_EXTERNAL_IP:-}" ]; then
    case "$TURN_EXTERNAL_IP" in
        *[!A-Fa-f0-9:./]*)
            echo "TURN_EXTERNAL_IP contains unsupported characters" >&2
            exit 64
            ;;
    esac
    printf 'external-ip=%s\n' "$TURN_EXTERNAL_IP" >> "$runtime_config"
fi

min_port="${TURN_MIN_PORT:-49160}"
max_port="${TURN_MAX_PORT:-49200}"
case "$min_port:$max_port" in
    *[!0-9:]*)
        echo "TURN_MIN_PORT and TURN_MAX_PORT must be numeric" >&2
        exit 64
        ;;
esac
if [ "$min_port" -lt 1 ] || [ "$max_port" -gt 65535 ] || [ "$min_port" -gt "$max_port" ]; then
    echo "TURN relay port range is invalid" >&2
    exit 64
fi
printf 'min-port=%s\nmax-port=%s\n' "$min_port" "$max_port" >> "$runtime_config"

exec turnserver -c "$runtime_config" --no-daemon
