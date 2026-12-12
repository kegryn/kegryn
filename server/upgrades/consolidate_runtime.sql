-- One-time conversion for the previous 029 schema or the PR's 030/031 pair.
-- Run with writers stopped. See upgrades/README.md for Atlas cutover.
BEGIN;

LOCK TABLE tools, agent_tools, inbound_voice_versions IN ACCESS EXCLUSIVE MODE;

ALTER TABLE inbound_voice_versions RENAME TO agent_bindings;
ALTER TABLE agent_bindings RENAME CONSTRAINT inbound_voice_versions_pkey TO agent_bindings_pkey;
ALTER TABLE agent_bindings RENAME CONSTRAINT inbound_voice_versions_phone_number_id_organization_id_fkey
    TO agent_bindings_phone_number_id_organization_id_fkey;
ALTER TABLE agent_bindings RENAME CONSTRAINT inbound_voice_versions_agent_version_id_organization_id_fkey
    TO agent_bindings_agent_version_id_organization_id_fkey;

ALTER TABLE agent_tools
    ALTER COLUMN tool_id SET DEFAULT gen_random_uuid(),
    ADD COLUMN name TEXT,
    ADD COLUMN description TEXT NOT NULL DEFAULT '',
    ADD COLUMN status TEXT NOT NULL DEFAULT 'active',
    ADD COLUMN deleted_at TIMESTAMPTZ;

UPDATE agent_tools AS b
SET name = t.name,
    description = t.description,
    status = t.status,
    deleted_at = t.deleted_at
FROM tools AS t
WHERE t.id = b.tool_id
  AND t.organization_id = b.organization_id;

ALTER TABLE agent_tools
    ALTER COLUMN name SET NOT NULL,
    ADD CONSTRAINT chk_agent_tools_name CHECK (length(trim(name)) > 0),
    ADD CONSTRAINT chk_agent_tools_status CHECK (status IN ('active', 'disabled')),
    DROP CONSTRAINT fk_agent_tools_tool_scope;

-- Retain unassigned definitions and original timestamps for operator review.
ALTER TABLE tools RENAME TO legacy_tools;

CREATE INDEX IF NOT EXISTS idx_agent_tools_version_name
    ON agent_tools (agent_version_id, name, operation)
    WHERE status = 'active' AND deleted_at IS NULL;

-- Published definitions are fixed. Status and deletion remain available for revocation.
CREATE TRIGGER reject_agent_tool_mutation
BEFORE DELETE OR UPDATE OF organization_id, agent_version_id, tool_id, operation,
    input_schema, configuration, created_at, name, description ON agent_tools
FOR EACH ROW EXECUTE FUNCTION reject_agent_version_mutation();

COMMIT;
