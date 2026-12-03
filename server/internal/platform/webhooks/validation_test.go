package webhooks

import (
	"net"
	"testing"
	"time"
)

func TestValidateEndpointURL(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{name: "public HTTPS", raw: "https://hooks.example.com/events"},
		{name: "HTTP", raw: "http://hooks.example.com/events", wantErr: true},
		{name: "localhost", raw: "https://localhost/events", wantErr: true},
		{name: "private IPv4", raw: "https://10.0.0.8/events", wantErr: true},
		{name: "private IPv6", raw: "https://[fd00::1]/events", wantErr: true},
		{name: "shared address space", raw: "https://100.64.0.1/events", wantErr: true},
		{name: "nonstandard port", raw: "https://hooks.example.com:8443/events", wantErr: true},
		{name: "userinfo", raw: "https://user:pass@hooks.example.com/events", wantErr: true},
		{name: "fragment", raw: "https://hooks.example.com/events#fragment", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateEndpointURL(test.raw)
			if (err != nil) != test.wantErr {
				t.Fatalf("ValidateEndpointURL(%q) error = %v, wantErr %v", test.raw, err, test.wantErr)
			}
		})
	}
}

func TestIsPublicIPRejectsReservedRanges(t *testing.T) {
	for _, raw := range []string{
		"127.0.0.1",
		"169.254.1.1",
		"100.64.0.1",
		"192.0.2.1",
		"198.18.0.1",
		"203.0.113.1",
		"2001:db8::1",
		"fd00::1",
	} {
		if isPublicIP(net.ParseIP(raw)) {
			t.Errorf("isPublicIP(%s) = true, want false", raw)
		}
	}
}

func TestSignPayloadAndVerifyPayload(t *testing.T) {
	secret := []byte("a signing secret with enough entropy for this test")
	payload := []byte(`{"type":"invoice.created"}`)
	timestamp := time.Unix(1_800_000_000, 0)

	signature := SignPayload(secret, payload, timestamp)
	if !VerifyPayload(secret, payload, timestamp, signature) {
		t.Fatal("expected generated signature to verify")
	}
	if VerifyPayload(secret, []byte(`{"type":"invoice.deleted"}`), timestamp, signature) {
		t.Fatal("signature verified for a modified payload")
	}
	if VerifyPayload([]byte("different signing secret"), payload, timestamp, signature) {
		t.Fatal("signature verified with a different secret")
	}
}
