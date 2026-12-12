CREATE OR REPLACE FUNCTION reject_agent_version_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'agent versions are immutable';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER reject_agent_version_mutation
BEFORE UPDATE OR DELETE ON agent_versions
FOR EACH ROW
EXECUTE FUNCTION reject_agent_version_mutation();
