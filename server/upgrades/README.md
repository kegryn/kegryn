# Runtime schema cutover

Fresh databases and databases at 020 can apply the current migration directory
normally. The new files 021–025 replace the previous runtime history. Table
existence checks alone cannot convert existing rows or reconcile Atlas revisions.

## Databases at the previous 029 or 031

Use this procedure only for a complete, successful installation of the old
029 (`bind_inbound_voice_versions`) or 031 (`create_provider_bindings`).
For an intermediate version, finish the corresponding old sequence first.
The abandoned `030_runtime_provisioning` preview needs a separate conversion.

1. Back up the database including the Atlas revision table. Stop writers,
   drain active calls and pause automatic migrations. Rehearse on a copy.
2. From `server/`, set `OLD_DIR` to the absolute path of the previous release's
   migrations and `DATABASE_URL` to the PostgreSQL URL used by Atlas. Use
   `PGURL` for the same database and schema in psql. Preserve any custom
   Atlas revision schema flags on every command.
3. Check the current version and choose the matching target below.

| Previous version | TARGET | Remaining work |
| --- | --- | --- |
| 029 | 024 | Atlas applies the provider tables and view in 025 |
| 031 | 025 | Existing provider tables and view stay in place |

```sh
atlas migrate status --dir "file://$OLD_DIR" --url "$DATABASE_URL"
atlas migrate validate --dir file://migrations
```

4. Set `TARGET` to the three-digit value above. Run the conversion once.
   The two `set` commands replace the runtime revision records after the
   schema conversion. They leave application data in place.

```sh
set -eu
case "${TARGET:?choose the target from the table}" in 024|025) ;; *) exit 1 ;; esac
psql "$PGURL" -X -v ON_ERROR_STOP=1 -f upgrades/consolidate_runtime.sql
atlas migrate set 020 --dir "file://$OLD_DIR" --url "$DATABASE_URL"
atlas migrate set "$TARGET" --dir file://migrations --url "$DATABASE_URL"
atlas migrate apply --dir file://migrations --url "$DATABASE_URL"
atlas migrate status --dir file://migrations --url "$DATABASE_URL"
```

5. Confirm version 025 with zero pending files. Check number assignments,
   tool permissions and existing invocation history before restarting services.
   Restore the backup if the cutover fails. Never replay the conversion on an
   already converted schema.

The conversion preserves tool IDs and copies each tool's metadata into its
version-specific assignments. Future disablement applies per assignment.
The old catalog remains in `legacy_tools` for review, including unassigned
definitions. The application no longer reads that table.
