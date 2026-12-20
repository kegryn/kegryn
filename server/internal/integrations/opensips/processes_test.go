package opensips

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestOriginateCarrierStatus(t *testing.T) {
	for _, tc := range []struct {
		status  string
		success bool
	}{
		{"200 OK", true},
		{"180 Ringing", false},
		{"407 Proxy Authentication Required", false},
		{"486 Busy Here", false},
		{"503 Unavailable", false},
		{"", false},
	} {
		t.Run(tc.status, func(t *testing.T) {
			const destination = "sip:+15555550101@carrier.example.test"
			edge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request struct {
					Method string
					Params map[string]string
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Error(err)
					return
				}
				if request.Method != "tm:uac_dlg" || request.Params["ruri"] != destination ||
					request.Params["next_hop"] != originationNextHop ||
					!strings.Contains(request.Params["headers"], "X-Kegryn-Pinned-IP: 192.0.2.1\r\n") {
					t.Error("unexpected private origination request")
				}
				_ = json.NewEncoder(w).Encode(Response{JSONRPC: "2.0", ID: 1, Result: map[string]string{"Status": tc.status}})
			}))
			defer edge.Close()
			ctx := context.Background()
			client, err := New(ctx, DefaultConfig(edge.URL))
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			req := OriginateRequest{
				CallID: uuid.New(), SIPCallID: uuid.NewString(), TrunkID: uuid.New(), TrunkEndpointID: uuid.New(),
				Destination: destination, CallerID: "+15555550100", EndpointHost: "carrier.example.test",
				EndpointPort: 5060, Transport: "udp", PinnedIP: net.ParseIP("192.0.2.1"),
			}
			result, err := client.Originate(ctx, req)
			if (err == nil) != tc.success || tc.success && result.SIPCallID != req.SIPCallID {
				t.Fatalf("result %+v, error %v", result, err)
			}
		})
	}
}

func TestRejectUnsafeSIPAddresses(t *testing.T) {
	for _, address := range []string{"sip:alice:secret@carrier.example.test", "sip:alice@example.test?Route=other", "sip:@example.test", "sip://alice@example.test", "123\r\nRoute: injected", "sip:alice@host@other"} {
		if _, err := outboundURI(address, "carrier.example.test"); err == nil {
			t.Errorf("accepted %q", address)
		}
	}
}
