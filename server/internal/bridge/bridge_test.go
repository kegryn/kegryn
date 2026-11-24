package bridge

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"
)

type allowVerifier struct{}

func (allowVerifier) Verify(context.Context, pgx.Tx, Invocation) error {
	return nil
}

func TestValidInvocation(t *testing.T) {
	invocation := Invocation{
		CallID: "call", AgentID: "agent", TaskID: "task",
		ToolName: "calendar", Operation: "create_event",
	}
	if !validInvocation(invocation) {
		t.Fatal("expected invocation to be valid")
	}
	invocation.ToolName = "calendar\nAuthorization: forged"
	if validInvocation(invocation) {
		t.Fatal("expected newline-containing tool name to be rejected")
	}
}

func TestRuntimeRouteRequiresRuntimeCertificate(t *testing.T) {
	handler := &Handler{}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /issue", handler.requireClient("runtime",
		func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))

	request := httptest.NewRequest(http.MethodPost, "/issue", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("got status %d, want %d", response.Code, http.StatusUnauthorized)
	}

	request = httptest.NewRequest(http.MethodPost, "/issue", nil)
	request.TLS = &tls.ConnectionState{
		PeerCertificates: []*x509.Certificate{{}},
		VerifiedChains:   [][]*x509.Certificate{{{}}},
	}
	request.TLS.PeerCertificates[0].Subject.CommonName = "runtime"
	request.TLS.VerifiedChains[0][0] = request.TLS.PeerCertificates[0]
	response = httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("got status %d, want %d", response.Code, http.StatusNoContent)
	}
}
