-- Each DID must be explicitly pinned before it can accept voice traffic.
CREATE TABLE inbound_voice_versions (
    phone_number_id UUID PRIMARY KEY,
    organization_id UUID NOT NULL,
    agent_version_id UUID NOT NULL,
    FOREIGN KEY (phone_number_id, organization_id)
        REFERENCES phone_numbers(id, organization_id) ON DELETE CASCADE,
    FOREIGN KEY (agent_version_id, organization_id)
        REFERENCES agent_versions(id, organization_id) ON DELETE RESTRICT
);
