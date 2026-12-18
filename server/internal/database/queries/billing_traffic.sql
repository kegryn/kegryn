-- name: CommitOutboundTraffic :one
SELECT commit_traffic(organization_id, id, id, 'outbound', 'outbound', created_at)::int AS duration
FROM calls WHERE id = sqlc.arg(id) AND organization_id = sqlc.arg(organization_id)
  AND direction = 'outbound' AND state = 'initiating' AND ended_at IS NULL;

-- name: CommitTurnTraffic :one
SELECT commit_traffic(sqlc.arg(organization_id)::uuid, gen_random_uuid(), NULL,
    'turn', 'turn', clock_timestamp())::int AS duration;

-- name: CommitRuntimeTraffic :one
SELECT commit_traffic(organization_id, sqlc.arg(operation_id)::uuid, id,
    sqlc.arg(stage)::text, sqlc.arg(provider)::text, created_at)::int AS duration
FROM calls WHERE id = sqlc.arg(id) AND organization_id = sqlc.arg(organization_id)
  AND traffic_live(organization_id, id);

-- name: TrafficLive :one
SELECT traffic_live(sqlc.arg(organization_id)::uuid, sqlc.arg(call_id)::uuid)::boolean AS live;

-- name: InboundTrafficAllowed :one
SELECT EXISTS (
    SELECT 1 FROM billing_traffic_commitments
    WHERE call_id = sqlc.arg(id)::uuid AND organization_id = sqlc.arg(organization_id)
      AND stage = 'inbound' AND deadline > statement_timestamp()
      AND traffic_live(organization_id, call_id)
) AS allowed;

-- name: BlockedOutboundCalls :many
SELECT id, sip_call_id FROM calls
WHERE direction = 'outbound' AND ended_at IS NULL AND sip_call_id IS NOT NULL
  AND EXISTS (SELECT 1 FROM billing_traffic_commitments WHERE call_id = calls.id AND stage = 'outbound')
  AND NOT traffic_live(organization_id, id)
ORDER BY created_at;
