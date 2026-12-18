-- name: RouteVoiceCall :one
SELECT b.organization_id, b.agent_id
FROM agent_bindings b
JOIN phone_numbers p ON p.id = b.phone_number_id AND p.organization_id = b.organization_id
JOIN organizations o ON o.id = b.organization_id
JOIN trunks t ON t.id = p.trunk_id AND t.organization_id = b.organization_id
JOIN configured_agents a ON a.id = b.agent_id AND a.organization_id = b.organization_id
WHERE p.number = sqlc.arg(number) AND t.id = sqlc.arg(trunk_id)
  AND p.voice_enabled AND p.status = 'active'
  AND o.status = 'active' AND o.deleted_at IS NULL
  AND a.ready
  AND t.status = 'active' AND t.inbound_enabled
  AND t.direction IN ('inbound','bidirectional') AND 'PCMU' = ANY(t.codecs)
  AND (SELECT count(*) FROM calls c WHERE c.trunk_id=t.id
       AND c.state IN ('initiating','ringing','answered','active')) < t.max_concurrent_calls
  AND (SELECT count(*) FROM calls c WHERE c.trunk_id=t.id
       AND c.created_at > statement_timestamp() - interval '1 second') < t.max_cps;

-- name: RingVoiceCall :exec
INSERT INTO calls(id, organization_id, trunk_id, direction, state, from_uri, to_uri, sip_call_id, started_at)
VALUES (sqlc.arg(id), sqlc.arg(organization_id), sqlc.arg(trunk_id)::uuid,
    'inbound','ringing',sqlc.arg(from_uri),sqlc.arg(to_uri),sqlc.arg(sip_call_id)::text,statement_timestamp());

-- name: ConfirmVoiceCall :execrows
UPDATE calls c
SET state='active', answered_at=statement_timestamp()
WHERE c.id=sqlc.arg(id) AND c.sip_call_id=sqlc.arg(sip_call_id)::text
  AND traffic_live(c.organization_id,c.id)
  AND c.direction='inbound' AND c.state='ringing' AND c.ended_at IS NULL
  AND EXISTS (SELECT 1 FROM runtime_sessions s WHERE s.id=c.id AND s.call_id=c.id AND s.state='active');

-- name: FinishVoiceCall :execrows
UPDATE calls c
SET state = CASE WHEN answered_at IS NULL THEN 'failed' ELSE 'completed' END,
    ended_at=statement_timestamp()
WHERE c.id=sqlc.arg(id) AND c.sip_call_id=sqlc.arg(sip_call_id)::text
  AND c.direction='inbound' AND c.ended_at IS NULL;

-- name: ExpireVoiceCalls :exec
UPDATE calls c
SET state = CASE WHEN c.answered_at IS NOT NULL AND EXISTS (
        SELECT 1 FROM runtime_sessions s
        WHERE s.id = c.id AND s.call_id = c.id AND s.state = 'completed'
    ) THEN 'completed' ELSE 'failed' END,
    ended_at = statement_timestamp()
WHERE c.direction='inbound' AND c.ended_at IS NULL
  AND EXISTS (SELECT 1 FROM runtime_sessions s WHERE s.call_id=c.id AND s.id=c.id
    AND (s.state IN ('failed','cancelled','completed') OR
         (c.state='active' AND c.updated_at < statement_timestamp() - interval '20 seconds') OR
         (c.state='ringing' AND c.created_at < statement_timestamp() - interval '45 seconds')));

-- name: VoiceCallLive :execrows
UPDATE calls c SET updated_at=statement_timestamp()
WHERE c.id=sqlc.arg(id) AND c.sip_call_id=sqlc.arg(sip_call_id)::text
  AND traffic_live(c.organization_id,c.id)
  AND c.direction='inbound' AND c.state='active' AND c.ended_at IS NULL
  AND c.updated_at > statement_timestamp() - interval '20 seconds'
  AND EXISTS (SELECT 1 FROM runtime_sessions s WHERE s.call_id=c.id AND s.id=c.id
              AND s.state='active');

-- name: LockVoiceTrunk :one
SELECT id FROM trunks WHERE id=sqlc.arg(id) FOR UPDATE;

-- name: EndedInboundSession :one
SELECT s.*
FROM runtime_sessions s
JOIN calls c
  ON c.id = s.call_id
 AND c.organization_id = s.organization_id
WHERE c.id = sqlc.arg(id)
  AND c.sip_call_id = sqlc.arg(sip_call_id)::text
  AND c.direction = 'inbound'
  AND s.id = c.id
  AND c.ended_at IS NOT NULL
FOR UPDATE OF s;
