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
