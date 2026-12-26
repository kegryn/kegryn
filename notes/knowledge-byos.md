# Knowledge and BYOS

Knowledge collections group sources under an organization. Agents can be attached to specific collections. The initial API creates and retrieves collections using the `knowledge:write` and `knowledge:read` scopes.

## Object storage and search

| Data | Where it belongs |
| --- | --- |
| Call audio, retained transcripts, and original Knowledge PDFs | The customer's Bring Your Own Storage (BYOS) bucket |
| Knowledge search index for live calls, including extracted text chunks and their embedding vectors | Qdrant |

Qdrant holds readable excerpts from the source PDFs. The search index can be rebuilt from the originals in BYOS. Kegryn stores uploaded PDFs under `kegryn/knowledge/{knowledge_id}/{source_id}/{revision_id}/` and records which storage integration owns each object. Recording policy controls audio capture independently of knowledge uploads.

PostgreSQL stores collection membership, agent attachments, revision state, and the active revision. The indexing worker upserts chunks under deterministic IDs and activates a revision after Qdrant confirms the writes. A failed replacement leaves the previous revision available.

## Implementation

Upload a PDF with `POST /v1/knowledge/{knowledge_id}/sources?name=FAQ`, using `Content-Type: application/pdf` and a raw body up to 10 MiB. Read the source revision with `GET /v1/knowledge/{knowledge_id}/sources/{source_id}`. The upload uses the active BYOS integration and records an `uploaded` revision after S3 accepts the file.

Attach or detach an agent with `PUT` or `DELETE /v1/knowledge/{knowledge_id}/agents/{agent_id}`. These operations use the knowledge write scope.

The upload commits the revision and its outbox job together. The worker consumes the job from JetStream, reads the PDF from the recorded BYOS destination, and extracts text using Poppler. PDF sources need a text layer. Scanned pages require OCR before upload. The revision status reports `ready` after indexing and `failed` if extraction fails or indexing exhausts its retries.

Set `KNOWLEDGE_OPENAI_API_KEY` on the API and worker to enable indexing and retrieval. Both use OpenAI `text-embedding-3-small`. Kegryn sends extracted text and search queries to the embedding API. Original PDFs stay in BYOS. The API and worker use the internal Qdrant endpoint at `qdrant:6334` by default.

Agents with Knowledge attached at call admission get the built-in `search_knowledge` tool. It accepts a query and returns up to three excerpts. The control plane resolves the agent and organization from the authenticated live session and checks current attachments and active revisions before returning excerpts. Detaching Knowledge removes it from search during an active call.
