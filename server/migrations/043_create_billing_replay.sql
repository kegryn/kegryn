CREATE TABLE IF NOT EXISTS billing_replay (
    singleton BOOLEAN PRIMARY KEY DEFAULT true CHECK (singleton),
    after_id TEXT NOT NULL DEFAULT '',
    next_run TIMESTAMPTZ NOT NULL DEFAULT now()
);
