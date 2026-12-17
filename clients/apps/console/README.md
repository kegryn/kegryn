# Kegryn Console

Set BACKEND_URL to the Go server origin at build time. The same-origin
/api/v1 rewrite forwards API requests to Go. Set FRONTEND_URL on the Go
server to the exact browser origin, including the port (local default
http://localhost:3001). Use HTTPS outside localhost.

Run bun dev and open /login. The server needs RELOOP_FROM, RELOOP_KEY
and AUTH_HMAC_KEYS. Generate each independent secret with openssl rand -hex 32.
During rotation prepend the new secret and a comma, keeping old keys for
at least the five-minute challenge lifetime across all replicas.
