CREATE TABLE IF NOT EXISTS runtime_instances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    identity TEXT NOT NULL,
    endpoint TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'registered',
    capabilities JSONB NOT NULL DEFAULT '{}'::JSONB,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
,
    CONSTRAINT uq_runtime_instances_identity UNIQUE (identity),
    CONSTRAINT chk_runtime_instances_identity CHECK (length(trim(identity)) > 0),
    CONSTRAINT chk_runtime_instances_endpoint CHECK (length(trim(endpoint)) > 0),
    CONSTRAINT chk_runtime_instances_status CHECK (status IN ('registered', 'draining', 'disabled')),
    CONSTRAINT chk_runtime_instances_capabilities CHECK (jsonb_typeof(capabilities) = 'object')
);

CREATE TRIGGER set_runtime_instances_updated_at
BEFORE UPDATE ON runtime_instances
FOR EACH ROW
EXECUTE FUNCTION set_updated_at();
