# Skill system

## Status

Proposed architecture. No implementation commitment.

## Objective

Provide reusable procedural capabilities that can be attached to multiple agents without duplicating instructions, knowledge references or tool configuration.

## Resource boundaries

| Resource | Responsibility |
| --- | --- |
| Agent instructions | Identity, behavior and conversational context |
| Knowledge | Factual information and retrieval |
| Skill | Task-specific procedures and resource references |
| Tool | Authorized action or live data access |
| Authorization policy | Determines whether an action may execute |

An organization owns skills independently of agents. A skill can reference knowledge bases and tools. Attaching a skill never implicitly grants tool execution permissions.

## Proposed API

`POST /v1/skills`

```json
{
  "name": "Appointment scheduling",
  "instructions": "Identify the requested department, check availability, confirm appointment details and obtain confirmation before booking.",
  "knowledge_base_ids": [
    "11111111-1111-4111-8111-111111111111"
  ],
  "tool_ids": [
    "22222222-2222-4222-8222-222222222222",
    "33333333-3333-4333-8333-333333333333"
  ]
}
```

Illustrative target contract; custom tool resources and association endpoints require separate design.

## Hospital example

A receptionist skill uses approved hospital information to route callers. An appointment scheduling skill checks availability through an authorized tool and confirms the requested booking before executing it. Patient-specific information requires identity verification and appropriate access. Clinical questions and uncertain information should be escalated to qualified staff.

## Runtime behavior

Resolve applicable skills within the agent's permitted configuration. Load relevant instructions and retrieve authorized knowledge. The model may propose actions, but the platform validates live call state, tool permissions, policy and task-scoped authorization before execution. Skills do not override platform security or agent-level restrictions.

## Open decisions

- Skill activation: explicit assignment, model selection or deterministic routing.
- Instruction precedence and conflicts between skills.
- Versioning, publication, rollback and session consistency.
- Agent-to-skill association API and tool permission intersection.
- Context and latency budgets, evaluation and observability.
- Whether structured workflows are needed beyond declarative instructions.

## Implementation sequence

Define knowledge and tool references, establish reusable skill contracts and authorization semantics, integrate skill resolution into the runtime, and verify cross-organization isolation and policy enforcement before adding more advanced workflows.

See [Knowledge system](knowledge.md).

## Patient-specific data boundary

Skills coordinate knowledge retrieval and authorized tools. For patient-specific requests, use trusted subject context rather than a model-selected patient identifier. Read-only tools still require authorization; sensitive writes require appropriate confirmation. See [Tool system](tools.md).
