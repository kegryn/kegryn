CREATE TABLE IF NOT EXISTS calls (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    trunk_id UUID,
    direction TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT 'initiating',
    media_state TEXT NOT NULL DEFAULT 'active',
    from_uri TEXT NOT NULL,
    to_uri TEXT NOT NULL,
    sip_call_id TEXT,
    started_at TIMESTAMPTZ,
    answered_at TIMESTAMPTZ,
    ended_at TIMESTAMPTZ,
    hangup_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_calls_id_organization UNIQUE (id, organization_id),
    CONSTRAINT fk_calls_trunk_scope
        FOREIGN KEY (trunk_id, organization_id)
        REFERENCES trunks(id, organization_id)
        ON DELETE RESTRICT,
    CONSTRAINT chk_calls_direction CHECK (direction IN ('inbound', 'outbound')),
    CONSTRAINT chk_calls_state CHECK (
        state IN ('initiating', 'ringing', 'answered', 'active', 'completed', 'failed', 'cancelled')
    ),
    CONSTRAINT chk_calls_media_state CHECK (media_state IN ('active', 'held')),
    CONSTRAINT chk_calls_from_uri CHECK (length(trim(from_uri)) > 0),
    CONSTRAINT chk_calls_to_uri CHECK (length(trim(to_uri)) > 0),
    CONSTRAINT chk_calls_timestamps CHECK (
        answered_at IS NULL OR started_at IS NULL OR answered_at >= started_at
    ),
    CONSTRAINT chk_calls_ended_at CHECK (
        ended_at IS NULL OR started_at IS NULL OR ended_at >= started_at
    )
);

CREATE INDEX IF NOT EXISTS idx_calls_organization_created
    ON calls (organization_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_calls_organization_state
    ON calls (organization_id, state, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_calls_trunk_id
    ON calls (trunk_id)
    WHERE trunk_id IS NOT NULL;



CREATE UNIQUE INDEX IF NOT EXISTS uq_calls_sip_call_id
    ON calls (sip_call_id)
    WHERE sip_call_id IS NOT NULL;

CREATE TRIGGER set_calls_updated_at
BEFORE UPDATE ON calls
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();

CREATE TABLE call_transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL,
    call_id UUID NOT NULL,
    destination TEXT NOT NULL,
    mode TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ,

    CONSTRAINT fk_call_transfers_call_scope
        FOREIGN KEY (call_id, organization_id)
        REFERENCES calls(id, organization_id)
        ON DELETE CASCADE,
    CONSTRAINT chk_call_transfers_destination
        CHECK (length(btrim(destination)) > 0),
    CONSTRAINT chk_call_transfers_mode
        CHECK (mode IN ('cold', 'warm')),
    CONSTRAINT chk_call_transfers_status
        CHECK (status IN ('pending', 'completed', 'failed', 'cancelled')),
    CONSTRAINT chk_call_transfers_finished_at
        CHECK (
            (status = 'pending' AND finished_at IS NULL)
            OR (status <> 'pending' AND finished_at IS NOT NULL AND finished_at >= created_at)
        )
);

CREATE UNIQUE INDEX uq_call_transfers_pending_call
    ON call_transfers (call_id)
    WHERE status = 'pending';

CREATE INDEX idx_call_transfers_call_history
    ON call_transfers (call_id, created_at DESC);
