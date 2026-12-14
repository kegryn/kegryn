package webhooks

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
)

func handler(secret string, process func(context.Context, Event) error) http.HandlerFunc {
	verifier := sdk.NewWebhookVerifier(secret)
	return func(w http.ResponseWriter, r *http.Request) {
		ok, err := verifier.Verify(r)
		if err != nil || !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, err := io.ReadAll(r.Body)
		var event Event
		if err != nil || json.Unmarshal(body, &event) != nil || event.ID == "" || event.Type == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if err = process(r.Context(), event); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}
