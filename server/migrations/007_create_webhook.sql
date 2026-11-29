-- 007_create_webhook.sql

CREATE TABLE IF NOT EXISTS webhook_endpoints (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id                UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name                     TEXT NOT NULL,
    url                      TEXT NOT NULL,
    secret_ciphertext        BYTEA NOT NULL,
    secret_key_version       INTEGER NOT NULL,
    subscribed_events        TEXT[] NOT NULL,
    enabled                  BOOLEAN NOT NULL DEFAULT TRUE,
    disabled_at              TIMESTAMPTZ,
    disabled_reason          TEXT,
    consecutive_failures     INTEGER NOT NULL DEFAULT 0,
    last_failure_at          TIMESTAMPTZ,
    last_failure_reason      TEXT,
    deleted_at               TIMESTAMPTZ,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_webhook_endpoints_name
        CHECK (length(btrim(name)) > 0),
    CONSTRAINT chk_webhook_endpoints_https
        CHECK (url ~ '^https://'),
    CONSTRAINT chk_webhook_endpoints_secret_key_version
        CHECK (secret_key_version > 0),
    CONSTRAINT chk_webhook_endpoints_secret_ciphertext
        CHECK (octet_length(secret_ciphertext) > 0 OR deleted_at IS NOT NULL),
    CONSTRAINT chk_webhook_endpoints_subscribed_events
        CHECK (
            cardinality(subscribed_events) > 0
            AND array_position(subscribed_events, '') IS NULL
            AND array_position(subscribed_events, NULL) IS NULL
        ),
    CONSTRAINT chk_webhook_endpoints_consecutive_failures
        CHECK (consecutive_failures >= 0),
    CONSTRAINT chk_webhook_endpoints_disabled_reason
        CHECK (
            disabled_reason IS NULL
            OR disabled_reason IN ('manual', 'failure_threshold')
        ),
    CONSTRAINT chk_webhook_endpoints_disabled_state
        CHECK (
            (enabled AND disabled_at IS NULL AND disabled_reason IS NULL)
            OR (NOT enabled AND disabled_at IS NOT NULL AND disabled_reason IS NOT NULL)
        ),
    CONSTRAINT chk_webhook_endpoints_deleted_state
        CHECK (deleted_at IS NULL OR NOT enabled)
);

CREATE INDEX IF NOT EXISTS idx_webhook_endpoints_tenant_id
    ON webhook_endpoints (tenant_id)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_webhook_endpoints_enabled
    ON webhook_endpoints (tenant_id, id)
    WHERE enabled AND deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_webhook_endpoints_subscribed_events
    ON webhook_endpoints USING GIN (subscribed_events);

CREATE TRIGGER trg_webhook_endpoints_set_updated_at
    BEFORE UPDATE ON webhook_endpoints
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();


CREATE TABLE IF NOT EXISTS webhook_events (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_event_id     UUID NOT NULL UNIQUE,
    tenant_id           UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    event_type          TEXT NOT NULL,
    object_type         TEXT NOT NULL,
    object_id           UUID NOT NULL,
    payload             JSONB NOT NULL,
    occurred_at         TIMESTAMPTZ NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_webhook_events_event_type
        CHECK (length(btrim(event_type)) > 0),
    CONSTRAINT chk_webhook_events_object_type
        CHECK (length(btrim(object_type)) > 0),
    CONSTRAINT chk_webhook_events_payload
        CHECK (jsonb_typeof(payload) = 'object')
);

CREATE INDEX IF NOT EXISTS idx_webhook_events_tenant_created
    ON webhook_events (tenant_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_webhook_events_event_type_created
    ON webhook_events (event_type, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_webhook_events_object
    ON webhook_events (object_type, object_id);


CREATE TABLE IF NOT EXISTS webhook_deliveries (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id            UUID NOT NULL REFERENCES webhook_events(id) ON DELETE CASCADE,
    endpoint_id         UUID REFERENCES webhook_endpoints(id) ON DELETE SET NULL,
    endpoint_name       TEXT NOT NULL,
    endpoint_url        TEXT NOT NULL,
    status              TEXT NOT NULL DEFAULT 'pending',
    attempts            INTEGER NOT NULL DEFAULT 0,
    replay_count        INTEGER NOT NULL DEFAULT 0,
    last_attempt_at     TIMESTAMPTZ,
    next_attempt_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    delivered_at        TIMESTAMPTZ,
    response_status     INTEGER,
    response_body       TEXT,
    last_error          TEXT,
    locked_at           TIMESTAMPTZ,
    locked_until        TIMESTAMPTZ,
    locked_by           TEXT,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT uq_webhook_deliveries_event_endpoint
        UNIQUE (event_id, endpoint_id),
    CONSTRAINT chk_webhook_deliveries_status
        CHECK (status IN ('pending', 'delivering', 'delivered', 'failed')),
    CONSTRAINT chk_webhook_deliveries_attempts
        CHECK (attempts >= 0),
    CONSTRAINT chk_webhook_deliveries_replay_count
        CHECK (replay_count >= 0),
    CONSTRAINT chk_webhook_deliveries_response_status
        CHECK (response_status IS NULL OR response_status BETWEEN 100 AND 599),
    CONSTRAINT chk_webhook_deliveries_lock
        CHECK (
            (locked_at IS NULL AND locked_until IS NULL AND locked_by IS NULL)
            OR (locked_at IS NOT NULL AND locked_until IS NOT NULL AND locked_by IS NOT NULL)
        ),
    CONSTRAINT chk_webhook_deliveries_delivered_at
        CHECK (
            (status = 'delivered' AND delivered_at IS NOT NULL)
            OR (status <> 'delivered' AND delivered_at IS NULL)
        ),
    CONSTRAINT chk_webhook_deliveries_response_body
        CHECK (response_body IS NULL OR octet_length(response_body) <= 16384)
);

CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_pending
    ON webhook_deliveries (next_attempt_at, created_at)
    WHERE status = 'pending';

CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_expired_leases
    ON webhook_deliveries (locked_until)
    WHERE status = 'delivering';

CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_endpoint_created
    ON webhook_deliveries (endpoint_id, created_at DESC);

CREATE TRIGGER trg_webhook_deliveries_set_updated_at
    BEFORE UPDATE ON webhook_deliveries
    FOR EACH ROW
    EXECUTE FUNCTION set_updated_at();
