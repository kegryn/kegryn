CREATE TABLE runtime_credentials (
    id UUID PRIMARY KEY,
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    ciphertext TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX runtime_credentials_by_org ON runtime_credentials (organization_id, created_at DESC);

-- Recovery and normal transitions share the same transactional outbox.
CREATE FUNCTION emit_runtime_transition() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    event JSONB;
    owner_generation BIGINT := NEW.generation;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.state = OLD.state THEN
            RETURN NEW;
        END IF;
        -- Fencing increments the generation to invalidate the old worker.
        owner_generation := OLD.generation;
    END IF;

    event := jsonb_build_object(
        'organization_id', NEW.organization_id, 'session_id', NEW.id,
        'call_id', NEW.call_id, 'agent_version_id', NEW.agent_version_id,
        'generation', owner_generation, 'state', NEW.state,
        'occurred_at', statement_timestamp()
    );
    INSERT INTO outbox_events(subject, aggregate_type, aggregate_id, payload)
    VALUES ('runtime.session.' || NEW.state, 'runtime_session', NEW.id, event);

    IF NEW.ended_at IS NOT NULL THEN
        INSERT INTO outbox_events(subject, aggregate_type, aggregate_id, payload)
        VALUES ('runtime.usage.recorded', 'runtime_session', NEW.id,
            event || jsonb_build_object('duration_ms',
                COALESCE(floor(extract(epoch FROM NEW.ended_at - NEW.started_at) * 1000), 0)));
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER runtime_transition
AFTER INSERT OR UPDATE OF state ON runtime_sessions
FOR EACH ROW EXECUTE FUNCTION emit_runtime_transition();
