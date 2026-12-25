# Kegryn documentation instructions

## Project

- Mintlify configuration lives in `docs.json`; pages use MDX with YAML frontmatter.
- Run `mint instructions` before changing Mintlify configuration when the CLI is available.
- Validate with `mint validate` and `mint broken-links`.

## Terminology and style

- Use Kegryn, Passage, voice agent, call-bound identity and zero-trust authorization consistently.
- Expand BYOC, BYOM and BYOS on first use.
- Use active voice, second person and sentence case headings.
- Format commands, identifiers and paths as code. Avoid em dashes.
- Keep examples concise and verify them against the implementation.

## Content boundaries

- Verify API contracts against `server/openapi.json` and relevant implementation before documenting them.
- Do not publish internal infrastructure details, credentials or speculative capabilities.
- Do not invent performance measurements, compliance claims or availability guarantees.
- Keep unfinished content out of production navigation.
- Use the established Kegryn palette from `clients/apps/web/lib/brand/tokens.ts` and Passage geometry from `clients/packages/ui/src/lib/brand.ts`.
