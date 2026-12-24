CREATE TABLE IF NOT EXISTS audit_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID REFERENCES organizations(id),
    actor_type TEXT NOT NULL,
    actor_id UUID,
    action TEXT NOT NULL,
    target_type TEXT NOT NULL,
    target_id UUID NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::JSONB,
    occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_audit_actor_type CHECK (
        (actor_type IN ('user', 'organization_token')
            AND organization_id IS NOT NULL AND actor_id IS NOT NULL)
        OR (actor_type IN ('user', 'system') AND organization_id IS NULL
            AND target_type = 'user' AND action LIKE 'identity.%'
            AND ((actor_type = 'user' AND actor_id IS NOT NULL AND actor_id = target_id) OR (actor_type = 'system' AND actor_id IS NULL)))
        OR (actor_type = 'anonymous' AND organization_id IS NULL AND actor_id IS NULL
            AND target_type = 'authentication_attempt' AND action = 'identity.authentication.failed')
    ),
    CONSTRAINT chk_audit_action_nonempty CHECK (length(trim(action)) > 0),
    CONSTRAINT chk_audit_target_type_nonempty CHECK (length(trim(target_type)) > 0)
);

CREATE INDEX idx_audit_events_organization_time
    ON audit_events (organization_id, occurred_at DESC, id DESC);

CREATE INDEX idx_audit_events_target
    ON audit_events (organization_id, target_type, target_id, occurred_at DESC);


CREATE FUNCTION reject_audit_event_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'audit events are append-only';
END;
$$;

CREATE TRIGGER trg_audit_events_append_only
BEFORE UPDATE OR DELETE ON audit_events
FOR EACH ROW EXECUTE FUNCTION reject_audit_event_mutation();
