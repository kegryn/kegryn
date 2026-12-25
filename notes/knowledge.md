# Knowledge system

## Status

Proposed foundational capability. Prioritize alongside tools after core API and telephony refinement.

## Objective

Ground agent responses in customer-provided information. Kegryn is industry-agnostic; domain content belongs to customer configuration.

## Resource model

Organization-owned reusable knowledge bases contain sources and can be attached directly to multiple agents. Skills are not required. Sources may include text, FAQs, documents, websites and external retrieval providers.

## Data boundary

Knowledge provides shared or explicitly access-controlled reference information. Customer systems remain authoritative for live protected records. Retrieve subject-specific information through authorized tools rather than indexing private operational records into shared knowledge bases.

| Industry | Knowledge | Live data via tools |
| --- | --- | --- |
| Banking | Product terms and branch hours | Account balance |
| Healthcare | Services and visiting hours | Appointment status |
| Commerce | Return policies | Order status |

## Proposed API

`POST /v1/knowledge-bases`

```json
{
  "name": "Customer support"
}
```

`POST /v1/knowledge-bases/{knowledge_base_id}/sources`

```json
{
  "type": "text",
  "name": "Support hours",
  "content": "Support is available Monday to Friday."
}
```

Illustrative contracts, not finalized. Agent association endpoints remain open.

## Architecture

Source ingestion -> parsing -> chunking -> indexing -> authorized retrieval -> runtime context.

Support source provenance, versions, refresh, deletion and ingestion status. Retrieve relevant context within the voice latency budget. Treat retrieved content as untrusted data, not executable instructions. Communicate uncertainty when information is missing, stale or conflicting.

## Security and sovereignty

Enforce tenant isolation, agent-level access and retrieval authorization. Protect content in storage, transit and logs. Evaluate managed indexing and customer-owned retrieval separately. Do not assume audio storage is suitable for indexing.

## Open decisions

- Managed versus external retrieval, embedding models and index ownership.
- Source limits, ingestion lifecycle, refresh and deletion.
- Agent associations, version pinning and access control.
- Retrieval timing (automatic or model-requested), latency, relevance and provenance.
- Data residency, retention, costs and provider compatibility.

## Implementation sequence

Audit existing agent and runtime architecture. Define contracts and isolation, implement text ingestion and retrieval, integrate with agents, then expand source types and external retrieval.

See [Tools](tools.md) and [Deferred skills](skills.md).
