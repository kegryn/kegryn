-- name: SeedVoiceAgent :exec
WITH org AS (
    INSERT INTO organizations (id, name) VALUES (sqlc.arg(organization_id), 'Voice test')
    RETURNING id
)
INSERT INTO agents (id, organization_id, name, instructions)
SELECT sqlc.arg(agent_id)::uuid, org.id, 'Agent', 'Fixture' FROM org;

-- name: SeedActiveSession :exec
WITH incoming AS (
    INSERT INTO calls (id, organization_id, direction, state, from_uri, to_uri)
    VALUES (sqlc.arg(session_id), sqlc.arg(organization_id), 'inbound', 'active', 'from', 'to')
    RETURNING id, organization_id
)
INSERT INTO runtime_sessions (
    id, organization_id, call_id, agent_id, runtime_instance_id,
    instructions, model_configuration, call_status_tool_id, state, started_at
)
SELECT c.id, c.organization_id, c.id, sqlc.arg(agent_id)::uuid, sqlc.arg(instance_id)::uuid,
       'Fixture', '{}', b.tool_id, 'active', statement_timestamp() - interval '2 seconds'
FROM incoming c
LEFT JOIN agent_tools b ON b.agent_id = sqlc.arg(agent_id) AND b.organization_id = c.organization_id
  AND b.name = 'call_status' AND b.operation = 'read' AND b.status = 'active' AND b.deleted_at IS NULL;

-- name: ExpireTestGrant :exec
UPDATE tool_invocations SET authorized_at = now() - interval '20 seconds',
    expires_at = now() - interval '10 seconds'
WHERE session_id = sqlc.arg(session_id) AND task_id = sqlc.arg(task_id);

-- name: EndTestCall :exec
UPDATE calls SET ended_at = clock_timestamp() WHERE id = sqlc.arg(call_id);

-- name: GetUsageExpectation :one
SELECT (SELECT e.id FROM outbox_events e WHERE e.subject = 'runtime.usage.recorded'
        AND e.aggregate_id = s.id) AS event_id,
       floor(extract(epoch FROM s.ended_at - s.started_at) * 1000)::bigint AS duration_ms
FROM runtime_sessions s WHERE s.id = sqlc.arg(session_id);

-- name: GetRecordedUsage :one
SELECT sum((metadata->>'duration_ms')::bigint)::bigint AS duration_ms
FROM processed_events
WHERE consumer_name = 'usage' AND metadata->>'session_id' = sqlc.arg(session_id)::text;
