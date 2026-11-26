#!/bin/sh
set -eu
umask 077

: "${TURN_REALM:?TURN_REALM must be set}"

case "$TURN_REALM" in
    ""|*[!A-Za-z0-9._:-]*|.*|*.|*..*)
        echo "TURN_REALM must be a DNS-style realm" >&2
        exit 64
        ;;
esac

if [ -n "${TURN_SHARED_SECRET_FILE:-}" ]; then
    if [ ! -r "$TURN_SHARED_SECRET_FILE" ]; then
        echo "TURN_SHARED_SECRET_FILE must point to a readable file" >&2
        exit 64
    fi
    TURN_SHARED_SECRET="$(cat "$TURN_SHARED_SECRET_FILE")"
else
    : "${TURN_SHARED_SECRET:?Set TURN_SHARED_SECRET or TURN_SHARED_SECRET_FILE}"
fi

case "$TURN_SHARED_SECRET" in
    ""|*[!A-Za-z0-9._~+/=-]*)
        echo "TURN_SHARED_SECRET must be a non-empty token without whitespace" >&2
        exit 64
        ;;
esac

runtime_dir="$(mktemp -d /tmp/coturn.XXXXXX)"
runtime_config="$runtime_dir/turnserver.conf"
chmod 0700 "$runtime_dir"
cat /etc/coturn/turnserver.conf > "$runtime_config"
chmod 0600 "$runtime_config"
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
if [ "${#min_port}" -gt 5 ] || [ "${#max_port}" -gt 5 ] ||
   [ "$min_port" -lt 1 ] || [ "$max_port" -gt 65535 ] ||
   [ "$min_port" -gt "$max_port" ]; then
    echo "TURN relay port range must be within 1-65535 and ordered" >&2
    exit 64
fi
printf 'min-port=%s\nmax-port=%s\n' "$min_port" "$max_port" >> "$runtime_config"

tls_cert="${TURN_TLS_CERT_FILE:-}"
tls_key="${TURN_TLS_KEY_FILE:-}"
if [ -n "$tls_cert" ] || [ -n "$tls_key" ]; then
    if [ -z "$tls_cert" ] || [ -z "$tls_key" ] ||
       [ ! -r "$tls_cert" ] || [ ! -r "$tls_key" ]; then
        echo "TURN_TLS_CERT_FILE and TURN_TLS_KEY_FILE must both be readable" >&2
        exit 64
    fi
    case "$tls_cert:$tls_key" in
        *[!A-Za-z0-9_./:-]*)
            echo "TURN TLS certificate paths contain unsupported characters" >&2
            exit 64
            ;;
    esac

    tls_port="${TURN_TLS_PORT:-5349}"
    case "$tls_port" in
        ""|*[!0-9]*)
            echo "TURN_TLS_PORT must be numeric" >&2
            exit 64
            ;;
    esac
    if [ "${#tls_port}" -gt 5 ] || [ "$tls_port" -lt 1 ] || [ "$tls_port" -gt 65535 ]; then
        echo "TURN_TLS_PORT must be between 1 and 65535" >&2
        exit 64
    fi
    printf 'tls-listening-port=%s\ncert=%s\n pkey=%s\n' "$tls_port" "$tls_cert" "$tls_key" >> "$runtime_config"
else
    printf 'no-tls\n' >> "$runtime_config"
fi

exec turnserver -c "$runtime_config" --no-daemon
