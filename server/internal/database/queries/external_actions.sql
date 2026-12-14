-- name: ActionRegionMismatch :one
SELECT EXISTS (
    SELECT 1
    FROM action_residency
    WHERE organization_id = sqlc.arg(organization_id)
      AND region <> sqlc.arg(region)
);

-- name: PinActionRegion :execrows
INSERT INTO action_residency (
    organization_id,
    region
)
VALUES (
    sqlc.arg(organization_id),
    sqlc.arg(region)
)
ON CONFLICT (organization_id) DO UPDATE
SET region = excluded.region
WHERE action_residency.region = excluded.region;

-- name: ListSessionActions :many
SELECT
    b.name,
    (b.configuration ->> 'binding')::text AS binding
FROM agent_tools b
JOIN runtime_sessions s
  ON s.agent_id = b.agent_id
  AND s.organization_id = b.organization_id
JOIN action_residency ar
  ON ar.organization_id = s.organization_id
  AND ar.region = sqlc.arg(region)
WHERE s.organization_id = sqlc.arg(organization_id)
  AND s.id = sqlc.arg(session_id)
  AND b.operation = 'invoke'
  AND b.status = 'active'
  AND b.deleted_at IS NULL
  AND b.created_at <= s.created_at
ORDER BY b.name;

-- name: ListActionPermissions :many
SELECT
    name,
    (configuration ->> 'binding')::text AS binding,
    (configuration ->> 'mode')::text AS mode
FROM agent_tools
WHERE organization_id = sqlc.arg(organization_id)
  AND agent_id = sqlc.arg(agent_id)
  AND operation = 'invoke'
  AND status = 'active'
  AND deleted_at IS NULL;

-- name: DisableChangedAction :exec
UPDATE agent_tools
SET
    status = 'disabled',
    deleted_at = clock_timestamp()
WHERE organization_id = sqlc.arg(organization_id)
  AND agent_id = sqlc.arg(agent_id)
  AND name = sqlc.arg(name)
  AND operation = 'invoke'
  AND status = 'active'
  AND (
      sqlc.arg(mode)::text = 'disabled'
      OR configuration ->> 'mode' IS DISTINCT FROM sqlc.arg(mode)
      OR configuration ->> 'binding' IS DISTINCT FROM sqlc.arg(binding)::text
  );

-- name: EnableAction :exec
INSERT INTO agent_tools (
    organization_id,
    agent_id,
    name,
    operation,
    description,
    input_schema,
    configuration,
    created_at
)
VALUES (
    sqlc.arg(organization_id),
    sqlc.arg(agent_id),
    sqlc.arg(name),
    'invoke',
    sqlc.arg(description),
    '{"type":"object","properties":{},"additionalProperties":false}',
    jsonb_build_object(
        'mode', sqlc.arg(mode)::text,
        'binding', sqlc.arg(binding)::text,
        'region', sqlc.arg(region)::text
    ),
    clock_timestamp()
)
ON CONFLICT (agent_id, name, operation)
    WHERE status = 'active'
      AND deleted_at IS NULL
DO NOTHING;

-- name: RecordActionPermission :exec
INSERT INTO action_events (
    organization_id,
    agent_id,
    name,
    operation,
    decision,
    actor_id
)
VALUES (
    sqlc.arg(organization_id),
    sqlc.arg(agent_id),
    sqlc.arg(name),
    'permission',
    sqlc.arg(decision),
    sqlc.arg(actor_id)::uuid
);

-- name: SimulateAction :one
SELECT mode::text
FROM live_external_actions
WHERE organization_id = sqlc.arg(organization_id)
  AND session_id = sqlc.arg(session_id)
  AND name = sqlc.arg(name)
  AND binding = sqlc.arg(binding)::text;

-- name: ListPendingActions :many
SELECT
    i.id AS invocation_id,
    t.name,
    i.agent_id,
    t.call_id,
    (i.created_at + interval '30 seconds')::timestamptz AS expires_at
FROM tool_invocations i
JOIN live_external_actions t
  ON t.session_id = i.session_id
  AND t.tool_id = i.tool_id
  AND t.generation = i.session_generation
WHERE i.organization_id = sqlc.arg(organization_id)
  AND i.state = 'pending'
  AND t.mode = 'approval'
  AND i.created_at > clock_timestamp() - interval '30 seconds'
  AND NOT EXISTS (
      SELECT 1
      FROM action_decisions
      WHERE invocation_id = i.id
  )
ORDER BY i.created_at
LIMIT 100;

-- name: DecideAction :execrows
INSERT INTO action_decisions (
    invocation_id,
    actor_id,
    approved
)
SELECT
    i.id,
    sqlc.arg(actor_id)::uuid,
    sqlc.arg(approved)::boolean
FROM tool_invocations i
JOIN live_external_actions t
  ON t.session_id = i.session_id
  AND t.tool_id = i.tool_id
  AND t.generation = i.session_generation
WHERE i.organization_id = sqlc.arg(organization_id)
  AND i.id = sqlc.arg(invocation_id)
  AND i.state = 'pending'
  AND t.mode = 'approval'
  AND i.created_at > clock_timestamp() - interval '30 seconds'
FOR UPDATE OF i
ON CONFLICT DO NOTHING;

-- name: RequestAction :one
INSERT INTO tool_invocations (
    organization_id,
    session_id,
    agent_id,
    tool_id,
    operation,
    task_id,
    session_generation,
    arguments_digest,
    state,
    created_at
)
SELECT
    t.organization_id,
    t.session_id,
    t.agent_id,
    t.tool_id,
    'invoke',
    sqlc.arg(task_id)::text,
    t.generation,
    sqlc.arg(arguments_digest)::bytea,
    'pending',
    clock_timestamp()
FROM live_external_actions t
WHERE t.organization_id = sqlc.arg(organization_id)
  AND t.session_id = sqlc.arg(session_id)
  AND t.call_id = sqlc.arg(call_id)
  AND t.agent_id = sqlc.arg(agent_id)
  AND t.runtime_instance_id = sqlc.arg(instance_id)::uuid
  AND t.generation = sqlc.arg(generation)
  AND t.name = sqlc.arg(name)
  AND t.binding = sqlc.arg(binding)::text
FOR SHARE OF t
ON CONFLICT (session_id, task_id) DO NOTHING
RETURNING id;

-- name: DenyPendingAction :exec
UPDATE tool_invocations
SET
    state = 'denied',
    completed_at = clock_timestamp()
WHERE id = sqlc.arg(invocation_id)
  AND state = 'pending';

-- name: GetActionDecision :one
SELECT CASE
    WHEN t.mode = 'automatic' OR d.approved THEN 'allow'
    WHEN d.approved = false THEN 'deny'
    ELSE 'wait'
END::text AS decision
FROM tool_invocations i
JOIN live_external_actions t
  ON t.session_id = i.session_id
  AND t.tool_id = i.tool_id
  AND t.generation = i.session_generation
LEFT JOIN action_decisions d
  ON d.invocation_id = i.id
WHERE i.id = sqlc.arg(invocation_id)
  AND t.runtime_instance_id = sqlc.arg(instance_id)::uuid
  AND i.state = 'pending';

-- name: AuthorizeAction :one
WITH live AS (
    SELECT t.*
    FROM live_external_actions t
    WHERE t.session_id = sqlc.arg(session_id)
      AND t.runtime_instance_id = sqlc.arg(instance_id)::uuid
      AND t.binding = sqlc.arg(binding)::text
    FOR SHARE OF t
)
UPDATE tool_invocations i
SET
    state = 'authorized',
    authorized_at = statement_timestamp(),
    expires_at = statement_timestamp() + interval '10 seconds'
FROM live t
WHERE i.id = sqlc.arg(invocation_id)
  AND i.state = 'pending'
  AND i.session_id = t.session_id
  AND i.tool_id = t.tool_id
  AND i.session_generation = t.generation
  AND i.created_at > clock_timestamp() - interval '30 seconds'
  AND (
      t.mode = 'automatic'
      OR EXISTS (
          SELECT 1
          FROM action_decisions
          WHERE invocation_id = i.id
            AND approved
      )
  )
RETURNING i.expires_at;

-- name: GetAuthorizedActionName :one
SELECT b.name
FROM tool_invocations i
JOIN agent_tools b
  ON i.tool_id = b.tool_id
  AND i.agent_id = b.agent_id
  AND i.operation = b.operation
WHERE i.id = sqlc.arg(invocation_id)
  AND i.organization_id = sqlc.arg(organization_id)
  AND i.state = 'authorized';

-- name: ConsumeAction :execrows
WITH live AS (
    SELECT t.*
    FROM live_external_actions t
    WHERE t.organization_id = sqlc.arg(organization_id)
      AND t.session_id = sqlc.arg(session_id)
      AND t.runtime_instance_id = sqlc.arg(instance_id)::uuid
      AND t.generation = sqlc.arg(generation)
      AND t.call_id = sqlc.arg(call_id)
      AND t.agent_id = sqlc.arg(agent_id)
      AND t.binding = sqlc.arg(binding)::text
      AND t.name = sqlc.arg(name)
    FOR SHARE OF t
)
UPDATE tool_invocations i
SET
    state = 'executing',
    consumed_at = statement_timestamp()
FROM live t
WHERE i.id = sqlc.arg(invocation_id)
  AND i.session_id = t.session_id
  AND i.tool_id = t.tool_id
  AND i.session_generation = t.generation
  AND i.state = 'authorized'
  AND i.expires_at > clock_timestamp()
  AND i.task_id = sqlc.arg(task_id)
  AND i.arguments_digest = sqlc.arg(arguments_digest)
  AND i.operation = 'invoke'
  AND (
      t.mode = 'automatic'
      OR EXISTS (
          SELECT 1
          FROM action_decisions
          WHERE invocation_id = i.id
            AND approved
      )
  );

-- name: CompleteAction :execrows
UPDATE tool_invocations
SET
    state = sqlc.arg(state),
    completed_at = clock_timestamp()
WHERE id = sqlc.arg(invocation_id)
  AND state = 'executing';

-- name: RecoverActions :exec
WITH stale AS (
    SELECT id
    FROM tool_invocations
    WHERE (state = 'pending' AND created_at < statement_timestamp() - interval '30 seconds')
       OR (state = 'authorized' AND expires_at <= statement_timestamp())
       OR (state = 'executing' AND consumed_at < statement_timestamp() - interval '30 seconds')
    ORDER BY created_at
    LIMIT 100
    FOR UPDATE SKIP LOCKED
)
UPDATE tool_invocations i
SET
    completed_at = clock_timestamp(),
    state = CASE i.state
        WHEN 'authorized' THEN 'expired'
        WHEN 'executing' THEN 'unknown'
        ELSE 'denied'
    END
FROM stale
WHERE i.id = stale.id;

-- name: ListActionEvents :many
SELECT *
FROM action_events
WHERE organization_id = sqlc.arg(organization_id)
  AND (sqlc.narg(call_id)::uuid IS NULL OR call_id = sqlc.narg(call_id))
  AND sequence > sqlc.arg(after_sequence)
ORDER BY sequence
LIMIT 1000;

-- name: ListActionReceipts :many
SELECT e.*
FROM action_events e
WHERE e.organization_id = sqlc.arg(organization_id)
  AND e.call_id = sqlc.arg(call_id)::uuid
  AND e.sequence > sqlc.arg(after_sequence)
  AND NOT EXISTS (
      SELECT 1
      FROM action_events newer
      WHERE newer.organization_id = e.organization_id
        AND newer.call_id = e.call_id
        AND newer.invocation_id = e.invocation_id
        AND newer.sequence > e.sequence
  )
ORDER BY e.sequence
LIMIT 1000;
