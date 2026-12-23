# Kegryn Console

Set BACKEND_URL to the Go server origin at build time. The same-origin
/api/v1 rewrite forwards API requests to Go. Set FRONTEND_URL on the Go
server to the exact browser origin, including the port (local default
http://localhost:3001). Use HTTPS outside localhost.

Run bun dev and open /login. The server needs RELOOP_FROM, RELOOP_KEY
and AUTH_HMAC_KEYS. Generate each independent secret with openssl rand -hex 32.
During rotation prepend the new secret and a comma, keeping old keys for
at least the five-minute challenge lifetime across all replicas.

When using a reverse proxy, configure TRUSTED_PROXY_CIDRS on the Go
server with only the proxy addresses. Ensure each trusted hop appends
the actual peer to X-Forwarded-For. Otherwise all requests from that
proxy share one authentication rate limit.

## Session and request boundaries

Use `request(method, path, schema, options)` for JSON endpoints. Pass a path
such as `/users/me` and the Zod schema of its actual response. The client
preserves pagination and decodes empty responses as `undefined`. Pass the
query's abort signal to cancel work when a view unmounts.

The dashboard and onboarding layouts check the current session. Go enforces
access on every protected request. Keep private data out of static pages and
server component payloads. The checkout payment link stays public.

- `useSession()` exposes the current query and a logout mutation. Pass
  `"current"`, `"all"` or a session UUID to `logout.mutate`.
- `useAuthFlow()` restores the current flow. Supply its version to
  `advance` on every transition after creation. Render the returned state.
- For tenant data, use `useOrganization().request` and prefix query keys
  with the same hook's `queryKey`. Switching organizations clears the old
  scoped queries and remounts the dashboard content.

Run `bun test` from this directory for HTTP contract checks.
