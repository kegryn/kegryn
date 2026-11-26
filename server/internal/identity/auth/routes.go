package auth

import "net/http"

// RegisterRoutes registers authentication endpoints on the supplied mux.
// The session endpoint is protected and expects a Bearer token forwarded by
// the trusted Next.js BFF.
func RegisterRoutes(mux *http.ServeMux, service *Service) {
	handler := NewHandler()
	mux.Handle("GET /auth/me", RequireSession(service)(http.HandlerFunc(handler.Me)))
}
