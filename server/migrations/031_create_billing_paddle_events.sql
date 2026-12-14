CREATE TABLE IF NOT EXISTS billing_paddle_events (
    event_id TEXT PRIMARY KEY CHECK (btrim(event_id) <> ''),
    event_type TEXT NOT NULL,
    processed_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
