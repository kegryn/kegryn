package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kegryn/kegryn/server/internal/integrations/paddle"
)

func TestSignature(t *testing.T) {
	client, err := paddle.NewClient(paddle.Config{
		Environment:   "sandbox",
		APIKey:        "test",
		WebhookSecret: "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(NewService(nil, nil, client))
	for _, tc := range []struct {
		secret string
		age    int64
		want   int
	}{{"wrong", 0, 401}, {"secret", 3600, 401}, {"secret", 0, 200}} {
		body := `{"event_id":"evt_1","event_type":"unhandled.event"}`
		ts := time.Now().Unix() - tc.age
		mac := hmac.New(sha256.New, []byte(tc.secret))
		fmt.Fprintf(mac, "%d:%s", ts, body)
		req := httptest.NewRequest("POST", "/", strings.NewReader(body))
		req.Header.Set("Paddle-Signature", fmt.Sprintf("ts=%d;h1=%x", ts, mac.Sum(nil)))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.want {
			t.Fatalf("status %d, expected %d", w.Code, tc.want)
		}
	}
}
