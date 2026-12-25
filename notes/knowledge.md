# Knowledge system

## Status

Proposed architecture. No implementation commitment.

## Objective

Ground voice agent answers in organization-owned, current information rather than relying solely on model training or agent instructions.

## Resource model

An organization owns reusable knowledge bases. Each knowledge base contains sources and can be associated with multiple agents or skills. Source types may include text, FAQs, documents, websites and external retrieval providers.

## Hospital example

A hospital receptionist retrieves approved operational information such as department locations, opening hours, visiting policies and services. It must not invent missing information or provide clinical diagnoses. Private patient records are not general knowledge sources; access requires separately authorized, identity-verified tools.

## Proposed API

`POST /v1/knowledge-bases`

```json
{
  "name": "Hospital information"
}
```

`POST /v1/knowledge-bases/{knowledge_base_id}/sources`

```json
{
  "type": "text",
  "name": "Visiting hours",
  "content": "General visiting hours are 2 PM to 6 PM daily."
}
```

Illustrative fictional content and proposed routes. Document upload, website ingestion and external retrieval contracts remain open.

## Architecture

Source ingestion -> parsing -> chunking -> indexing -> authorized retrieval -> runtime context.

Support source provenance, versions, refresh, deletion and ingestion status. Retrieve only relevant context within the voice runtime latency budget. Treat retrieved content as untrusted data, not executable instructions. If information is missing, stale or conflicting, communicate uncertainty and offer appropriate handoff.

## Security and sovereignty

Enforce organization isolation, agent-level access and retrieval authorization. Protect sensitive content in storage, transit and logs. Prevent retrieved content from overriding authorization policy. Evaluate managed indexing and customer-owned retrieval separately; do not assume audio storage is suitable for knowledge indexing.

## Open decisions

- Managed versus external retrieval, embedding models and index ownership.
- Source limits, ingestion lifecycle, refresh and deletion semantics.
- Agent and skill associations, version pinning and access control.
- Retrieval latency, context budget, relevance evaluation and provenance.
- Data residency, retention, costs and provider compatibility.

## Implementation sequence

Define resource contracts and isolation first, then text ingestion and retrieval, runtime integration, additional source types and external retrieval support. Audit existing agent and runtime architecture before implementation.

## Patient-specific data boundary

Do not ingest private patient records into shared knowledge bases. Live patient-specific questions require a read-only tool against the hospital system, with verified identity, subject-scoped authorization and disclosure controls. See [Tool system](tools.md).
