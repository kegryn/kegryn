# Kegryn Console

The Console uses Better Auth for browser authentication, Prisma 7 for PostgreSQL persistence, and Reloop for transactional email delivery.

## Environment

Configure these server-side variables:

- `BETTER_AUTH_SECRET`: a cryptographically random secret of at least 32 characters.
- `BETTER_AUTH_URL`: the canonical Console origin, for example `http://localhost:3001`.
- `DATABASE_URL`: PostgreSQL connection URL.
- `RELOOP_KEY`: Reloop API key.
- `RELOOP_FROM`: sender address on a verified Reloop sending domain.
- `GO_API_URL`: Go API origin, without the `/v1` suffix.
- `BFF_IDENTITY_PRIVATE_KEY`: Ed25519 private key in PKCS#8 PEM format. Newlines may be supplied as `\\n`.
- `BFF_IDENTITY_KEY_ID`: key identifier sent in the JWT `kid` header.
- `BFF_IDENTITY_ISSUER`: optional assertion issuer; defaults to `BETTER_AUTH_URL`.
- `BFF_IDENTITY_AUDIENCE`: optional assertion audience; defaults to `kegryn-api`.
- `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET`: optional Google OAuth credentials.
- `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET`: optional GitHub OAuth credentials.

OAuth providers are enabled only when both credentials for that provider are configured. BFF signing and Go API variables are required when the backend proxy is used.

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

## Go API BFF

Browser API requests use `/api/v1/*`. The catch-all Route Handler validates the Better Auth session, signs a 60-second Ed25519 identity assertion, and forwards the request to the configured Go API origin.

The proxy only exposes the route groups explicitly listed in `server/client.ts`. It does not forward Better Auth cookies or browser-supplied identity headers. API-key authentication remains a direct Go API concern; the Console BFF does not handle or exchange API keys.

Go must independently verify the assertion using the corresponding Ed25519 public key and perform all user, organization, membership, API-key, and resource authorization. The assertion identifies the Better Auth subject only; it carries no organization or permission claims.
