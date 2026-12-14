package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSignature(t *testing.T) {
	called := 0
	h := handler("secret", func(_ context.Context, e Event) error { called++; return nil })
	for _, tc := range []struct {
		secret string
		age    int64
		want   int
	}{{"wrong", 0, 401}, {"secret", 3600, 401}, {"secret", 0, 200}} {
		body := `{"event_id":"evt_1","event_type":"subscription.created"}`
		ts := time.Now().Unix() - tc.age
		mac := hmac.New(sha256.New, []byte(tc.secret))
		fmt.Fprintf(mac, "%d:%s", ts, body)
		req := httptest.NewRequest("POST", "/", strings.NewReader(body))
		req.Header.Set("Paddle-Signature", fmt.Sprintf("ts=%d;h1=%x", ts, mac.Sum(nil)))
		w := httptest.NewRecorder()
		h(w, req)
		if w.Code != tc.want {
			t.Fatalf("status %d, expected %d", w.Code, tc.want)
		}
	}
	if called != 1 {
		t.Fatalf("processed %d events", called)
	}
}
