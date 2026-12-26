# Kegryn clients

Use Node.js 24 and Bun 1.4.5. Run these commands from `clients/`.

```sh
bun install --frozen-lockfile
BACKEND_URL=http://localhost:8080 bun run dev
```

Set `BACKEND_URL` to the Go API origin for your deployment. The console reads
it when Next.js builds its rewrites. See [console setup](apps/console/README.md)
for the matching Go origin and proxy settings.

| Workspace        | Local port | Responsibility                                               |
| ---------------- | ---------- | ------------------------------------------------------------ |
| `apps/web`       | 3000       | Public marketing and legal routes                            |
| `apps/console`   | 3001       | Authentication, onboarding, management and checkout          |
| `packages/ui`    | —          | Shared visual components, styling, fonts and class utilities |
| `packages/email` | 3002       | React Email previews and HTML generation for the Go server   |

## Boundaries

Keep routes and layouts under each app's `app/`. Colocate route-specific
components in private folders such as `_components/`. Share code across
routes within an app through its `@/` alias. Import reusable visual primitives
through `@kegryn/ui` exports. Keep API calls and business rules out of shared UI.
Each app scans its own Tailwind classes and the shared components.

Console requests under `/api/v1/` go to Go's `/v1/` routes. Go owns identity,
sessions, entitlements and payment confirmation. Only the console uses
`NEXT_PUBLIC_PADDLE_CLIENT_TOKEN` for the Paddle.js checkout build.
Never expose the Paddle API key or webhook secret in either client.

The email workspace builds independently. The server image embeds
`packages/email/out/*.html`. Keep browser modules out of that build.

## Verification

```sh
export BACKEND_URL=https://api.example.test
bun run lint
bun run typecheck
bun run build
```

Type checking generates Next.js route types before checking each app.
Run `bun run format` to apply workspace formatting.

## Design system

Both apps set `className="dark"` on the root HTML element. Remove that class
to use the light palette. Keep the theme on the root so portals and native
controls use the same colors.

Use `@kegryn/ui/components/*` for the shared shadcn Base Luma components.
Use `Container` from `@kegryn/ui/components/layout` for compact forms, reading
columns or wide pages. Its `width` options are `compact`, `reading` and `wide`.
`Grid` fits as many 18rem columns as the available width permits and shrinks
to one column on small screens.

- Use `text-display`, `text-title` and `text-heading` for fluid heading sizes.
  Choose the HTML heading level from the document structure.
- Use `font-mono` for code and identifiers, and `tabular-nums` for live figures.
- Use `px-gutter` for page edges, `py-section` for sections and `gap-stack`
  for groups. The container already applies the page gutter.
- Use labeled badges with `success`, `warning` or `destructive` variants for
  live, preview and blocked states. Keep the default button neutral.

## API contracts

From the repository root, run `buf generate proto --template proto/buf.gen.yaml`
on a fresh checkout and after protobuf changes. This step uses remote plugins.
With the generated Go bindings and client and Go dependencies installed,
run `make contracts`. This renders the embedded email templates, writes the OpenAPI
3.1 document to `server/openapi.json` and generates the types in
`clients/packages/api/src/schema.d.ts`. Commit both generated files. CI checks
that they match the Go operations. With dependencies cached, generation runs
offline without a running server, database or credentials.

The document covers identity, organizations, ownership transfers, members,
invitations, billing, agents, provider credentials, model verification, tools, SIP trunks,
numbers, calls, network policies and the signed Paddle webhook.
Use `usePlatform()` for API credentials, webhook deliveries, storage, audit, retention and
network policies.
Keep one-time tokens and signing secrets in transient UI state only.
Use `useMedia()` for runtime sessions, WebRTC credentials and recordings.
Use `streamRecording` with an AbortSignal to keep playback authenticated and cancellable.
Use `useTelephony()` for routing and call controls. Generate a unique key per
call creation, hangup or number creation and reuse it only for retries of that action.
Use `lib/api/agents.ts` for agent operations. Keep provider keys out of query
keys and cached mutation variables.
For tenancy reads, use the generated React Query options from
`lib/api/tenancy.ts` in the console. They scope caches by session and tenant
and pair organization path parameters with the required header. Use the
membership provider's actions to refresh those caches after writes.
Huma generates the OpenAPI contract and Chi serves the routes. Identity handlers use strict JSON decoding. The browser manages
the flow and session cookies. A delivery failure may include a committed flow
version, and an absent current flow returns HTTP 204. Register new Huma
operations in their Chi groups and include the same registrations in
`server/cmd/openapi`. The console uses `@kegryn/api` through the same-origin
`/api` proxy. Keep runtime response validation at the network boundary.

Use `useBilling()` inside the organization provider. Subscription writes
return 202 while Paddle processes the change. Read entitlements for effective
capacity and reuse the original request ID when retrying a top-up. The Paddle
webhook stays outside the browser API.

The API workspace pins TypeScript 5.9 for the compiler API used by
`openapi-typescript`. Other workspaces retain their existing compiler.
