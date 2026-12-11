CREATE TABLE runtime_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL,
    call_id UUID NOT NULL,
    agent_version_id UUID NOT NULL,
    runtime_instance_id UUID REFERENCES runtime_instances(id) ON DELETE RESTRICT,
    state TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'starting', 'active', 'stopping', 'completed', 'failed', 'cancelled')),
    generation BIGINT NOT NULL DEFAULT 1 CHECK (generation > 0),
    started_at TIMESTAMPTZ,
    ended_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (id, organization_id, agent_version_id),
    FOREIGN KEY (call_id, organization_id) REFERENCES calls(id, organization_id) ON DELETE RESTRICT,
    FOREIGN KEY (agent_version_id, organization_id) REFERENCES agent_versions(id, organization_id) ON DELETE RESTRICT,
    CHECK (state NOT IN ('starting', 'active', 'stopping') OR runtime_instance_id IS NOT NULL),
    CHECK ((state IN ('completed', 'failed', 'cancelled')) = (ended_at IS NOT NULL)),
    CHECK (ended_at IS NULL OR started_at IS NULL OR ended_at >= started_at)
);

CREATE UNIQUE INDEX uq_runtime_sessions_live_call ON runtime_sessions (call_id)
    WHERE state IN ('pending', 'starting', 'active', 'stopping');
CREATE INDEX idx_runtime_sessions_organization_created ON runtime_sessions (organization_id, created_at DESC);
CREATE INDEX idx_runtime_sessions_instance_state ON runtime_sessions (runtime_instance_id, state);

CREATE TRIGGER set_runtime_sessions_updated_at
BEFORE UPDATE ON runtime_sessions
FOR EACH ROW EXECUTE FUNCTION set_updated_at();
