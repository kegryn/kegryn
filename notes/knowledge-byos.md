# Knowledge and BYOS

Knowledge collections group sources under an organization. Agents can be attached to specific collections. The initial API creates and retrieves collections using the `knowledge:write` and `knowledge:read` scopes.

## Object storage and search

| Data | Where it belongs |
| --- | --- |
| Call audio, retained transcripts, and original Knowledge PDFs | The customer's Bring Your Own Storage (BYOS) bucket |
| Knowledge search index for live calls, including extracted text chunks and their embedding vectors | Qdrant |

Qdrant holds readable excerpts from the source PDFs. The search index can be rebuilt from the originals in BYOS. Kegryn stores uploaded PDFs under `kegryn/knowledge/{knowledge_id}/{source_id}/{revision_id}/` and records which storage integration owns each object. Recording policy controls audio capture independently of knowledge uploads.

PostgreSQL stores collection membership, agent attachments, revision state, and the active revision. The indexing worker should upsert chunks using deterministic IDs and activate a revision after indexing succeeds. A failed replacement leaves the previous revision available. Retrieval must filter by organization, attached collection, and active revision from trusted runtime state.

## Implementation

Upload a PDF with `POST /v1/knowledge/{knowledge_id}/sources?name=FAQ`, using `Content-Type: application/pdf` and a raw body up to 10 MiB. Read the source revision with `GET /v1/knowledge/{knowledge_id}/sources/{source_id}`. The upload uses the active BYOS integration and records an `uploaded` revision after S3 accepts the file.

Attach or detach an agent with `PUT` or `DELETE /v1/knowledge/{knowledge_id}/agents/{agent_id}`. These operations use the knowledge write scope.

PDF extraction, Qdrant indexing, revision activation, and call-time retrieval remain to be wired. Uploaded PDFs become available to agents after that workflow is implemented. Transcript persistence is outside this Knowledge implementation.
