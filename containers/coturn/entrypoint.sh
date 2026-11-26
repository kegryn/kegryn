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

secret_file=/run/secrets/turn_shared_secret
if [ ! -r "$secret_file" ]; then
    echo "Missing readable secret: $secret_file" >&2
    exit 64
fi
TURN_SHARED_SECRET="$(cat "$secret_file")"

case "$TURN_SHARED_SECRET" in
    ""|*[!A-Za-z0-9._~+/=-]*)
        echo "TURN shared secret must be a non-empty token without whitespace" >&2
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

# Fixed relay range; keep this in sync with Compose port publishing.
printf 'min-port=49160\nmax-port=49200\n' >> "$runtime_config"

# TLS is enabled automatically when the standard mounted certificate pair exists.
tls_cert=/etc/coturn/certs/tls.crt
tls_key=/etc/coturn/certs/tls.key
if [ -e "$tls_cert" ] || [ -e "$tls_key" ]; then
    if [ ! -r "$tls_cert" ] || [ ! -r "$tls_key" ]; then
        echo "Both /etc/coturn/certs/tls.crt and tls.key must be readable" >&2
        exit 64
    fi
    printf 'tls-listening-port=5349\ncert=%s\npkey=%s\n' "$tls_cert" "$tls_key" >> "$runtime_config"
else
    printf 'no-tls\n' >> "$runtime_config"
fi

exec turnserver -c "$runtime_config" --no-daemon
