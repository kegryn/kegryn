# Documentation architecture

This contributor-facing plan defines the information architecture for Kegryn's Mintlify documentation. Publish only completed, verified pages in navigation.

## Navigation

Two top-level tabs: Documentation and API Reference.

| Group | Planned pages |
| --- | --- |
| Get started | Introduction, quickstart, authentication, organizations |
| Core concepts | Agents, calls, runtime sessions, tools |
| Telephony | Overview, SIP trunks, endpoints, trunk authentication, phone numbers, inbound calls, outbound calls, WebRTC |
| Voice runtime | Providers, speech-to-text, language models, text-to-speech, recordings |
| Identity & authorization | Overview, call-bound identity, tool authorization, ephemeral credentials, network policies, audit events |
| Infrastructure | BYOC, BYOM, BYOS, provider credentials, storage integrations, retention policies, webhooks |
| Platform management | API credentials, members, roles and permissions, billing, concurrency, usage |
| Guides | Task-oriented integration workflows |

## Directory conventions

```text
docs/
  docs.json
  index.mdx
  quickstart.mdx
  authentication.mdx
  concepts/
  telephony/
  runtime/
  identity/
  infrastructure/
  platform/
  guides/
  api-reference/
  logo/
  images/
```

Use lowercase kebab-case filenames, stable URLs and sentence-case page titles. Do not create empty pages solely to populate directories.

## API reference

Use server/openapi.json as the source contract. Review each operation for intended public developer access before exposing it. Exclude internal callbacks and console-only operations unless explicitly approved. Preserve operation schemas and authentication requirements in the public specification. Do not assume that every operation in the server specification is public.

## Terminology

Distinguish calls from runtime sessions, authentication sessions from runtime sessions, and API credentials from provider credentials and ephemeral task-scoped credentials.

## Publishing sequence

1. Establish navigation and URL conventions.
2. Write introduction and a verified quickstart.
3. Add core concepts and telephony.
4. Add runtime, identity and infrastructure documentation.
5. Review and integrate public OpenAPI operations.
6. Add platform management and guides as verified.

This plan is not a statement of feature availability. Verify each page against the implementation before publication.
