#!/usr/bin/env bash
# Disposable, socket-only PostgreSQL cluster. Never use the operator's target.
set -euo pipefail
migration=$(realpath "$(dirname "$0")/../../server/migrations/013_create_outbox.sql")
root=$(mktemp -d /tmp/kegryn-drill.XXXXXXXX)
cleanup() {
    if [[ -f "$root/data/postmaster.pid" ]]; then
        pg_ctl -D "$root/data" -m fast -w stop
    fi
    rm -rf "$root"
}
trap cleanup EXIT
unset PGSERVICE PGHOSTADDR PGOPTIONS PGPASSWORD PGDATABASE
export PGHOST="$root" PGUSER=drill PGPORT=5432
initdb -D "$root/data" -U drill -A trust >/dev/null
start() {
    pg_ctl -D "$root/data" -l "$root/log" -o "-k $root -h ''" -w start
}
start
createdb source_db
psql -X -v ON_ERROR_STOP=1 -d source_db -f "$migration"
psql -X -v ON_ERROR_STOP=1 -d source_db <<'SQL'
INSERT INTO outbox_events(subject, aggregate_type, aggregate_id, payload)
VALUES ('runtime.usage.recorded','runtime_session',gen_random_uuid(),'{"duration_ms":4000}');
INSERT INTO processed_events(consumer_name,event_id,metadata)
SELECT 'usage',id,payload FROM outbox_events;
SQL
backup=$(realpath "$(dirname "$0")/../compose/backup.sh")
snapshot=$(POSTGRES_USER=drill POSTGRES_DB=source_db "$backup" "$root/archives" --local)
[[ $(stat -c %a "$snapshot") == 600 ]]
if POSTGRES_USER=drill POSTGRES_DB=missing_db "$backup" "$root/archives" --local 2>"$root/expected-error"; then
    echo "backup unexpectedly succeeded on missing database" >&2
    exit 1
fi
[[ $(find "$root/archives" -name '*.dump' | wc -l) == 1 ]]
# Abrupt shutdown of this drill's disposable cluster only.
pg_ctl -D "$root/data" -m immediate -w stop
start
createdb restored_db
pg_restore --exit-on-error --single-transaction -d restored_db "$snapshot"
for database in source_db restored_db; do
    psql -X -v ON_ERROR_STOP=1 -d "$database" <<'SQL'
DO $$
BEGIN
    IF (SELECT count(*) FROM processed_events JOIN outbox_events
        ON event_id=id AND metadata=payload WHERE consumer_name='usage') <> 1
    THEN RAISE EXCEPTION 'missing or mismatched receipt before replay'; END IF;
END $$;
INSERT INTO processed_events(consumer_name,event_id,metadata)
SELECT 'usage',id,payload FROM outbox_events ON CONFLICT DO NOTHING;
DO $$
BEGIN
    IF (SELECT count(*) FROM outbox_events) <> 1 OR
       (SELECT count(*) FROM processed_events) <> 1 OR
       (SELECT sum((metadata->>'duration_ms')::int) FROM processed_events) IS DISTINCT FROM 4000
    THEN RAISE EXCEPTION 'recovered accounting mismatch'; END IF;
END $$;
SQL
done
