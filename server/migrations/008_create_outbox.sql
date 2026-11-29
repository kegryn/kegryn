-- 008_create_outbox.sql

CREATE TABLE IF NOT EXISTS outbox_events (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subject         TEXT NOT NULL,
    aggregate_type  TEXT NOT NULL,
    aggregate_id    UUID NOT NULL,
    payload         JSONB NOT NULL,
    headers         JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    available_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at    TIMESTAMPTZ,
    failed_at       TIMESTAMPTZ,
    attempts        INTEGER NOT NULL DEFAULT 0,
    last_error      TEXT,
    locked_at       TIMESTAMPTZ,
    locked_until    TIMESTAMPTZ,
    locked_by       TEXT,

    CONSTRAINT chk_outbox_events_subject
        CHECK (length(btrim(subject)) > 0),
    CONSTRAINT chk_outbox_events_aggregate_type
        CHECK (length(btrim(aggregate_type)) > 0),
    CONSTRAINT chk_outbox_events_payload
        CHECK (jsonb_typeof(payload) = 'object'),
    CONSTRAINT chk_outbox_events_headers
        CHECK (jsonb_typeof(headers) = 'object'),
    CONSTRAINT chk_outbox_events_attempts
        CHECK (attempts >= 0),
    CONSTRAINT chk_outbox_events_terminal_state
        CHECK (published_at IS NULL OR failed_at IS NULL),
    CONSTRAINT chk_outbox_events_lock
        CHECK (
            (locked_at IS NULL AND locked_until IS NULL AND locked_by IS NULL)
            OR (locked_at IS NOT NULL AND locked_until IS NOT NULL AND locked_by IS NOT NULL)
        )
);

CREATE INDEX IF NOT EXISTS idx_outbox_events_pending
    ON outbox_events (available_at, created_at)
    WHERE published_at IS NULL AND failed_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_outbox_events_expired_leases
    ON outbox_events (locked_until)
    WHERE published_at IS NULL AND failed_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_outbox_events_aggregate
    ON outbox_events (aggregate_type, aggregate_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_outbox_events_failed
    ON outbox_events (failed_at DESC)
    WHERE failed_at IS NOT NULL;


CREATE TABLE IF NOT EXISTS processed_events (
    consumer_name  TEXT NOT NULL,
    event_id       UUID NOT NULL,
    processed_at   TIMESTAMPTZ NOT NULL DEFAULT now(),

    PRIMARY KEY (consumer_name, event_id),

    CONSTRAINT chk_processed_events_consumer_name
        CHECK (length(btrim(consumer_name)) > 0)
);

CREATE INDEX IF NOT EXISTS idx_processed_events_processed_at
    ON processed_events (processed_at);
