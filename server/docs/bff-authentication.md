# Go API authentication boundary

The Console authenticates browser users with Better Auth. The Next.js BFF validates the Better Auth session and forwards an Ed25519-signed, short-lived identity assertion to the Go API.

The Go API must not create, persist, refresh, or revoke browser authentication sessions. It verifies the BFF assertion, resolves the external subject to a Go-owned user, and performs authorization against Go-owned organizations, memberships, roles, API keys, and resources.

The BFF assertion identifies an authenticated user and the Better Auth session that authenticated the request. It does not carry organization membership, roles, permissions, or API-key authority. Go remains responsible for resolving those values.

Go-owned call sessions, SIP dialogs, and other runtime lifecycle state are not browser authentication sessions and remain part of the domain model.

## Assertion verification

The Go API accepts only Ed25519-signed JWT assertions from the configured Console issuer and for the configured Go API audience. Verification must enforce the expected algorithm, key ID, issuer, audience, subject, session ID, issued-at time, and short expiration. The public key is configured on the Go API; the private signing key remains in the Console BFF.

The assertion session ID is a revocation handle, not a Go session record. Revocation enforcement must use a dedicated revocation signal/store and must not recreate a parallel Better Auth session database.

## Scope

This change removes Go-owned browser authentication lifecycle and provider-token storage. It does not remove Go user records, identity mapping, authorization, organization credentials, API keys, or telephony call/dialog state.
