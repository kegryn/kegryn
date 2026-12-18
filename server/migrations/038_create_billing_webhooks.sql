CREATE TABLE IF NOT EXISTS billing_paddle_events (
    event_id TEXT PRIMARY KEY CHECK (btrim(event_id) <> ''),
    event_type TEXT NOT NULL,
    processed_at TIMESTAMPTZ DEFAULT now(),
    retry_payload JSONB,
    retry_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_billing_event_retry
    ON billing_paddle_events (retry_at, event_id)
    WHERE processed_at IS NULL;

CREATE TABLE IF NOT EXISTS billing_replay (
    singleton BOOLEAN PRIMARY KEY DEFAULT true CHECK (singleton),
    after_id TEXT NOT NULL DEFAULT '',
    next_run TIMESTAMPTZ NOT NULL DEFAULT now()
);
