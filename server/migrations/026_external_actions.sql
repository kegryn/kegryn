-- The first connector grant pins the organization to this regional stack.
CREATE TABLE action_residency (
    organization_id UUID PRIMARY KEY,
    region TEXT NOT NULL CHECK (length(region) BETWEEN 1 AND 64)
);

-- Approval is specific to one immutable invocation and cannot be transferred.
CREATE TABLE action_decisions (
    invocation_id UUID PRIMARY KEY REFERENCES tool_invocations(id),
    actor_id UUID NOT NULL,
    approved BOOLEAN NOT NULL,
    decided_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

CREATE TABLE action_events (
    sequence BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    organization_id UUID NOT NULL,
    call_id UUID,
    agent_id UUID NOT NULL,
    invocation_id UUID REFERENCES tool_invocations(id),
    name TEXT NOT NULL,
    operation TEXT NOT NULL,
    decision TEXT NOT NULL,
    actor_id UUID,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX action_events_export ON action_events(organization_id, sequence);
CREATE INDEX action_events_call ON action_events(organization_id, call_id, sequence);

CREATE FUNCTION record_action_event() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    invocation UUID;
    event_name TEXT;
    reviewer UUID;
BEGIN
    IF TG_TABLE_NAME = 'action_decisions' THEN
        invocation := NEW.invocation_id;
        reviewer := NEW.actor_id;
        event_name := CASE WHEN NEW.approved THEN 'approved' ELSE 'rejected' END;
    ELSE
        invocation := NEW.id;
        event_name := NEW.state;
    END IF;
    INSERT INTO action_events(organization_id, call_id, agent_id, invocation_id,
                              name, operation, decision, actor_id)
    SELECT i.organization_id, s.call_id, i.agent_id, i.id, b.name, i.operation, event_name, reviewer
    FROM tool_invocations i
    JOIN runtime_sessions s ON s.id=i.session_id
    JOIN agent_tools b ON b.tool_id=i.tool_id AND b.agent_id=i.agent_id AND b.operation=i.operation
    WHERE i.id=invocation;
    RETURN NEW;
END;
$$;

CREATE TRIGGER invocation_timeline AFTER INSERT OR UPDATE OF state ON tool_invocations
FOR EACH ROW EXECUTE FUNCTION record_action_event();
CREATE TRIGGER review_timeline AFTER INSERT ON action_decisions
FOR EACH ROW EXECUTE FUNCTION record_action_event();

-- Bindings apply to sessions created after the grant. A replacement cannot
-- silently expand the authority of a running session.
CREATE VIEW live_external_actions AS
SELECT s.organization_id, s.id AS session_id, s.call_id, s.agent_id, s.generation,
       s.runtime_instance_id, b.name, b.tool_id, b.configuration->>'binding' AS binding,
       b.configuration->>'mode' AS mode
FROM runtime_sessions s
JOIN action_residency ar ON ar.organization_id=s.organization_id
JOIN calls c ON c.id=s.call_id AND c.organization_id=s.organization_id
JOIN agents a ON a.id=s.agent_id AND a.organization_id=s.organization_id
JOIN runtime_instances w ON w.id=s.runtime_instance_id
JOIN agent_tools b ON b.agent_id=s.agent_id AND b.organization_id=s.organization_id
WHERE s.state='active' AND s.updated_at > statement_timestamp()-interval '30 seconds'
  AND c.state IN ('answered','active') AND c.ended_at IS NULL
  AND (s.id<>c.id OR c.updated_at > statement_timestamp()-interval '20 seconds')
  AND a.status='active' AND a.deleted_at IS NULL AND w.status IN ('registered','draining')
  AND b.configuration->>'region'=ar.region
  AND b.operation='invoke' AND b.status='active' AND b.deleted_at IS NULL
  AND b.created_at<=s.created_at AND b.configuration->>'mode' IN ('automatic','approval');

ALTER TABLE tool_invocations
    DROP CONSTRAINT chk_tool_invocations_state,
    DROP CONSTRAINT chk_tool_invocations_terminal_timestamp,
    ADD CONSTRAINT chk_tool_invocations_state CHECK (
        state IN ('pending','denied','authorized','executing','succeeded','failed','expired','unknown')
    ),
    ADD CONSTRAINT chk_tool_invocations_terminal_timestamp CHECK (
        (state IN ('denied','succeeded','failed','expired','unknown')) = (completed_at IS NOT NULL)
    ),
    ADD CONSTRAINT chk_unknown_consumed CHECK (state <> 'unknown' OR consumed_at IS NOT NULL);

CREATE INDEX tool_action_recovery ON tool_invocations(created_at)
    WHERE state IN ('pending','authorized','executing');
