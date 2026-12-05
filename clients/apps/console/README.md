# Kegryn Console

The Console uses Better Auth for browser authentication, Prisma 7 for PostgreSQL persistence, and Reloop for transactional email delivery.

## Environment

Configure these server-side variables:

- `BETTER_AUTH_SECRET`: a cryptographically random secret of at least 32 characters.
- `BETTER_AUTH_URL`: the canonical Console origin, for example `http://localhost:3001`.
- `DATABASE_URL`: PostgreSQL connection URL.
- `RELOOP_KEY`: Reloop API key.
- `RELOOP_FROM`: sender address on a verified Reloop sending domain.
- `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET`: optional Google OAuth credentials.
- `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET`: optional GitHub OAuth credentials.

OAuth providers are enabled only when both credentials for that provider are configured.

## Database

Run commands from `clients/apps/console`:

```sh
bun run db:generate
bun run db:migrate
```

For deployment, apply committed migrations with:

```sh
bun run db:deploy
```

The Prisma schema maps Better Auth data to the `auth_*` tables. These tables are isolated from the Go server's domain tables.

## Authentication

Better Auth is exposed through `/api/auth/*`. The server-side configuration lives in `lib/auth.ts`; browser-side methods are exported from `lib/auth-client.ts`.

Magic-link emails are sent through the shared server-only Reloop client in `lib/reloop.ts`.

This change is limited to the Console. It does not change the Go server's authentication contract or forward Better Auth sessions to the Go API.
