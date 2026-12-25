# Skill system

## Status

Deferred. Preserve the concept without introducing a new resource, API or execution engine now.

## Initial agent architecture

Agents use instructions, knowledge bases and tools directly. Existing authorization governs tool execution. No skill dependency is required.

Illustrative future agent configuration (not a finalized API contract):

```json
{
  "name": "Customer support",
  "instructions": "Assist customers with their requests.",
  "knowledge_base_ids": [],
  "tool_ids": []
}
```

## Future purpose

A skill could package reusable procedural instructions, knowledge references and tool references for multiple agents. Domain-specific procedures belong to customer configuration, not Kegryn core.

Skills may coordinate retrieval and tool invocation but must never implicitly grant permissions or override authorization policy.

## Revisit criteria

Revisit when knowledge and custom tools are operational and repeated agent configurations demonstrate a need for reusable procedures. Evaluate whether simple composition is sufficient before introducing workflow execution.

## Deferred decisions

- Skill resource and association contracts.
- Explicit assignment versus dynamic activation.
- Instruction precedence and conflicts.
- Versioning, publication, rollback and session consistency.
- Tool permission intersection, evaluation and observability.
- Declarative instructions versus structured workflows.

No skill endpoints, modules or migrations are proposed for the initial implementation.

See [Knowledge](knowledge.md) and [Tools](tools.md).
