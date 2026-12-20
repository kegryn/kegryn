package s3

import (
	"net/http"
	"testing"
)

// Redirect only the test binary's SDK requests. Production keeps its private-network egress guard.
func UseTestTransport(t *testing.T, transport http.RoundTripper) {
	previous := httpClient
	httpClient = &http.Client{Transport: transport}
	t.Cleanup(func() { httpClient = previous })
}
