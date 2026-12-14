ALTER TABLE retention_policies
    DROP CONSTRAINT chk_retention_policies_resource,
    ADD CONSTRAINT chk_retention_policies_resource
        CHECK (resource IN ('recordings', 'audit_events', 'conversations'));
