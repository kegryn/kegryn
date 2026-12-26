# Knowledge and BYOS

Knowledge collections group sources under an organization. Agents can be attached to specific collections. The initial API creates and retrieves collections using the `knowledge:write` and `knowledge:read` scopes.

## Object storage and search

Use the organization's existing storage integration for source files. Generate keys under `kegryn/knowledge/{knowledge_id}/{source_id}/{revision_id}/`. Each revision references the storage integration that owns its object. Recording policy controls audio capture independently of knowledge uploads.

Qdrant stores derived text and vectors. The original documents live in the customer bucket. PostgreSQL stores collection membership, agent attachments, revision state, and the active revision. An indexing worker should upsert chunks using deterministic IDs and publish a revision only after indexing succeeds. A failed replacement leaves the previous revision available. Retrieval must filter by organization, attached collection and active revision from trusted runtime state.

## Implementation

The first change adds the collection API and the schema for sources, BYOS revisions, and agent attachments. PDF upload and extraction, the Qdrant indexing worker, attachment management, and call-time retrieval follow.
