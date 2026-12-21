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
