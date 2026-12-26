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

Compose runs one private FastEmbed service with the quantized `nomic-ai/nomic-embed-text-v1.5-Q` model on CPU. The image downloads the pinned ONNX snapshot at build time and verifies inference with networking disabled. During operation, the API and worker send queries and PDF chunks to this service on a private network. The service needs no API key and has no external network access. Retrieved excerpts are shared with the agent's configured language model to answer the caller.

Documents and queries use Nomic's `search_document:` and `search_query:` prefixes. PostgreSQL records the model ID, snapshot revision, and 768 dimensions when a revision is ready. Search selects matching revisions and queries the corresponding Qdrant collection using cosine similarity. Changing the embedding model requires rebuilding that collection from BYOS before switching search over.

Outside Compose, set `KNOWLEDGE_EMBEDDINGS_ADDRESS` on the API and worker to the private embedding service's host and port. The index uses `QDRANT_ADDRESS`, which defaults to `qdrant:6334`.

Agents with Knowledge attached at call admission get the built-in `search_knowledge` tool. It accepts a query and returns up to three excerpts. The control plane resolves the agent and organization from the authenticated live session and checks current attachments and active revisions before returning excerpts. Detaching Knowledge removes it from search during an active call.
