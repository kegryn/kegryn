CREATE TABLE runtime_instances (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    identity TEXT NOT NULL UNIQUE CHECK (length(trim(identity)) > 0),
    endpoint TEXT NOT NULL CHECK (length(trim(endpoint)) > 0),
    status TEXT NOT NULL DEFAULT 'registered' CHECK (status IN ('registered', 'draining', 'disabled')),
    capabilities JSONB NOT NULL DEFAULT '{}'::JSONB CHECK (jsonb_typeof(capabilities) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TRIGGER set_runtime_instances_updated_at
BEFORE UPDATE ON runtime_instances
FOR EACH ROW EXECUTE FUNCTION set_updated_at();
