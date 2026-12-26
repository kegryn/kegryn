package trunks

import (
	"net/netip"
	"slices"
	"testing"

	"github.com/google/uuid"
)

func TestNormalizeSourceIPs(t *testing.T) {
	got, err := normalizeSourceIPs("ip", []string{"192.0.2.12/24", "192.0.2.0/24", "2001:db8::5/64"})
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("2001:db8::/64")}
	if !slices.Equal(got, want) {
		t.Fatalf("source IPs = %v, want %v", got, want)
	}

	for _, tc := range []struct {
		name   string
		method string
		values []string
	}{
		{name: "empty IP allowlist", method: "ip"},
		{name: "invalid CIDR", method: "ip", values: []string{"192.0.2.12"}},
		{name: "CIDR on digest", method: "digest", values: []string{"192.0.2.0/24"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := normalizeSourceIPs(tc.method, tc.values); err == nil {
				t.Fatal("invalid source IP configuration accepted")
			}
		})
	}
}

func TestNormalizeCreateRequiresInboundSetupAfterCreation(t *testing.T) {
	req := CreateTrunk{
		CarrierID:      uuid.New(),
		Name:           "Production",
		Host:           "sip.example.com",
		InboundEnabled: new(true),
	}
	if err := normalizeCreate(&req); err == nil {
		t.Fatal("accepted inbound traffic before authentication was configured")
	}
	req.InboundEnabled = new(false)
	if err := normalizeCreate(&req); err != nil {
		t.Fatal(err)
	}
}
