# Knowledge and BYOS

Knowledge collections group sources under an organization. Agents can be attached to specific collections. The initial API creates and retrieves collections using the `knowledge:write` and `knowledge:read` scopes.

## Object storage and search

Use the organization's existing storage integration for source files. Generate keys under `kegryn/knowledge/{knowledge_id}/{source_id}/{revision_id}/`. Each revision references the storage integration that owns its object. Recording policy controls audio capture independently of knowledge uploads.

Qdrant stores derived text and vectors. The original documents live in the customer bucket. PostgreSQL stores collection membership, agent attachments, revision state, and the active revision. An indexing worker should upsert chunks using deterministic IDs and publish a revision only after indexing succeeds. A failed replacement leaves the previous revision available. Retrieval must filter by organization, attached collection and active revision from trusted runtime state.

## Implementation

Upload a PDF with `POST /v1/knowledge/{knowledge_id}/sources?name=FAQ`, using `Content-Type: application/pdf` and a raw body up to 10 MiB. Read the source revision with `GET /v1/knowledge/{knowledge_id}/sources/{source_id}`. The upload uses the active BYOS integration and records an `uploaded` revision after S3 accepts the file.

Attach or detach an agent with `PUT` or `DELETE /v1/knowledge/{knowledge_id}/agents/{agent_id}`. These operations use the knowledge write scope.

PDF extraction, Qdrant indexing, revision activation and call-time retrieval remain to be wired. An uploaded PDF is not yet available to agents.
