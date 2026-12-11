# Kegryn Console

The Console uses Better Auth for browser authentication, Prisma 7 for PostgreSQL persistence, and Reloop for transactional email delivery.

## Environment

Configure these server-side variables:

- `BETTER_AUTH_SECRET`: a cryptographically random secret of at least 32 characters.
- `BETTER_AUTH_URL`: the canonical Console origin, for example `http://localhost:3001`.
- `DATABASE_URL`: PostgreSQL connection URL.
- `RELOOP_KEY`: Reloop API key.
- `RELOOP_FROM`: sender address on a verified Reloop sending domain.
- `BACKEND_URL`: trusted Go API origin, without a path, query, or fragment.
- `BFF_IDENTITY_PRIVATE_KEY`: Ed25519 private key in PKCS#8 PEM format. Newlines may be supplied as `\\n`.
- `BFF_IDENTITY_KEY_ID`: key identifier sent in the JWT `kid` header.
- `GOOGLE_CLIENT_ID` and `GOOGLE_CLIENT_SECRET`: optional Google OAuth credentials.
- `GITHUB_CLIENT_ID` and `GITHUB_CLIENT_SECRET`: optional GitHub OAuth credentials.

OAuth providers are enabled only when both credentials for that provider are configured. BFF signing and backend URL variables are required when the backend proxy is used. Production deployments must use HTTPS for `BACKEND_URL`.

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

Browser API requests use `/api/v1/*`. The catch-all Route Handler validates the current Better Auth session, signs a 10-second Ed25519 identity assertion, and forwards the request to the configured backend origin.

The assertion contains the Better Auth user subject and session ID (`sid`), but no organization IDs, roles, or permissions. Go must verify the signature, issuer, audience, expiry, and key ID, then resolve the user and authorize the operation using Go-owned organization and permission data.

The short assertion lifetime bounds the time an already-issued assertion can remain valid after a session is revoked. For immediate revocation enforcement, Go must additionally check the assertion's `sid` against revocation state in Valkey. Better Auth remains the authoritative session store; the Go revocation entry is a security signal, not a second session database. Session-revocation propagation and Go-side Valkey enforcement must be implemented before claiming immediate revocation.

The proxy only exposes route groups explicitly listed in `server/client.ts`. It constructs the upstream URL from the fixed `BACKEND_URL` origin and validated path segments, never follows redirects, and does not forward browser cookies, authorization headers, identity headers, forwarding headers, or the browser Origin. Only explicitly selected request and response headers are forwarded.

API-key authentication remains a direct Go API concern. The Console BFF does not handle or exchange API keys. Go remains authoritative for internal user mapping, organizations, memberships, API keys, scopes, and resource authorization.

### Hybrid BFF assertions

Better Auth still validates the browser session. With
`BFF_IDENTITY_ML_DSA_PRIVATE_KEY` set, the BFF signs the same 10-second assertion
with Ed25519 and ML-DSA-65. The private key is a PKCS#8 PEM supported by Node.js
24. Both signatures use the same `BFF_IDENTITY_KEY_ID` and must verify.

1. Add the matching ML-DSA-65 public key to the Go server's
   `BFF_IDENTITY_ML_DSA_PUBLIC_KEYS` setting as `kid=base64(SPKI DER)`. Keep the
   matching Ed25519 entry in `BFF_IDENTITY_PUBLIC_KEYS`. The server accepts
   comma-separated key pairs for rotation.
2. Enable ML-DSA signing on the Console and verify authenticated API calls.
3. Set `BFF_IDENTITY_REQUIRE_HYBRID=true` on Go after all Console instances
   emit hybrid assertions. This rejects single-signature BFF assertions.

The bearer format is `hybrid.` followed by base64url-encoded JWS General JSON.
The hybrid protected headers carry the distinct `kegryn-bff+jwt` type. Check
request-header limits at each proxy with actual assertions before enforcing
the new format. This setting covers BFF assertions. TLS negotiation and
Better Auth session configuration have their own deployment settings.
