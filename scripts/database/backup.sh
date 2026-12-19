#!/bin/sh
# Run on the host. Only a verified archive is published to the backup directory.
set -eu
umask 077
dir=${1:?supply a private backup directory}
mode=${2:-compose}
mkdir -p "$dir"
exec 9>"$dir/.kegryn.lock"
flock -n 9 || exit 1
tmp=$(mktemp "$dir/.kegryn.XXXXXXXX")
trap 'rm -f "$tmp"' EXIT
trap 'exit 1' INT TERM HUP
postgres() {
    if [ "${mode}" = "--local" ]; then
        "$@"
    else
        docker compose --env-file .env -f deploy/compose/compose.yaml exec -T postgres "$@"
    fi
}
postgres sh -ec 'exec pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc' > "$tmp"
postgres pg_restore --file=/dev/null < "$tmp"
archive="$dir/kegryn-$(date -u +%Y%m%dT%H%M%SZ).dump"
mv "$tmp" "$archive"
printf '%s\n' "$archive"
find "$dir" -maxdepth 1 -type f -name 'kegryn-????????T??????Z.dump' -mtime +7 -delete
