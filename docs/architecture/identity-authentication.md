# Console BFF and Go API identity provisioning

## Decision

The Next.js Console remains the browser-facing BFF. Stytch Consumer owns authentication and session lifecycle. The Go API verifies Stytch session JWTs and owns Kegryn application identity. PostgreSQL persists Kegryn users.

## Authentication flow

1. The Console starts Google OAuth, GitHub OAuth, or Email Magic Link authentication through Stytch.
2. The Console callback exchanges the Stytch callback token for a Stytch session.
3. Before issuing browser cookies, the callback calls the Go API identity-provisioning endpoint with the new session JWT.
4. The Go API verifies the JWT, obtains trusted user profile data from Stytch using the verified Stytch user ID, and idempotently creates or updates the Kegryn user.
5. Only after provisioning succeeds does the Console set its HttpOnly session cookies.
6. Subsequent Console BFF requests forward the session JWT to the Go API as a Bearer token.
7. Logout and refresh remain Console-to-Stytch operations; the Go API does not manage browser sessions.

## Go API contract

- `POST /auth/provision`: authenticated, idempotent user resolution/provisioning. No identity or profile fields are accepted from the browser request body. The verified Stytch principal is authoritative.
- `GET /auth/me`: authenticated read of the persisted Kegryn user. It does not create or update users.

Provisioning uses `identity_issuer = 'stytch'` and `identity_subject = <verified Stytch user ID>`. Email is profile data, not the identity key. A unique-email conflict must not silently merge two identities.

## Boundaries

- Stytch owns OAuth, Magic Links, and session lifecycle.
- The Console owns callback handling and HttpOnly cookie creation, refresh, and clearing.
- The Go API owns JWT verification, trusted identity resolution, and application-facing authentication endpoints.
- PostgreSQL owns durable Kegryn user records.
- Authentication middleware remains responsible for authentication only; it does not perform database provisioning.
- A provisioning failure prevents the callback from issuing an authenticated Console session. Errors must be observable; they must not be swallowed.

## Out of scope

- Login UI and protected-page wiring.
- Tenant membership or authorization policy.
- BYOC carrier configuration and carrier ownership.
- Account linking or merging across independently created Stytch users.
- Rate limiting and abuse controls for Magic Link requests.

## Implementation sequence

1. Implement the Go user repository and identity provisioning service against the existing users migration and sqlc queries.
2. Add authenticated `POST /auth/provision` and database-backed `GET /auth/me`.
3. Wire the Console callback to provision before setting cookies.
4. Add focused tests for JWT identity trust, idempotent provisioning, email conflicts, and callback failure behavior.