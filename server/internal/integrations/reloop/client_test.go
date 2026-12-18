package reloop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVerificationDelivery(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		response string
		accepted bool
	}{
		{"accepted", 200, `{"success":true,"messageId":"mail-test"}`, true},
		{"unconfirmed", 200, `{"success":true}`, false},
		{"rejected", 422, `{"message":"private provider error"}`, false},
		{"outage", 503, `{"message":"private provider error"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct {
					HTML string
					Text string
					To   []string
				}
				if r.Method != "POST" || r.URL.Path != "/api/mail/v1/send" ||
					json.NewDecoder(r.Body).Decode(&body) != nil || len(body.To) != 1 ||
					body.To[0] != "recipient@example.com" || body.Text != "012345" || !strings.Contains(body.HTML, ">012345<") {
					t.Error("invalid verification email request")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.response))
			}))
			defer server.Close()
			client, err := NewClient("test-key", "sender@example.com")
			if err != nil {
				t.Fatal(err)
			}
			client.options.BaseURL = server.URL
			_, err = client.Send(t.Context(), "recipient@example.com", "Verification", "<p>012345</p>", "012345")
			if (err == nil) != tc.accepted || (err != nil && strings.Contains(err.Error(), "private")) {
				t.Fatal("unexpected delivery outcome or provider error disclosure")
			}
		})
	}
}
