package webhooks

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/kegryn/kegryn/server/internal/database/pgconv"
	"github.com/kegryn/kegryn/server/internal/database/sqlc"
	"github.com/kegryn/kegryn/server/internal/security/egress"
)

const maxResponseBody = 4096

type webhookTestData struct {
	Test bool `json:"test"`
}
type webhookTestEvent struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	OccurredAt time.Time       `json:"occurred_at"`
	Data       webhookTestData `json:"data"`
}

type HTTPSender struct {
	client *http.Client
}

func newWebhookClient() *http.Client {
	return &http.Client{
		Transport: egress.NewTransport(),
		Timeout:   10 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func NewHTTPSender() *HTTPSender {
	return &HTTPSender{client: newWebhookClient()}
}

func (s *HTTPSender) Send(ctx context.Context, delivery sqlc.ClaimWebhookDeliveriesRow) DeliveryAttempt {
	body, err := json.Marshal(DeliveryEnvelope{
		ID:         delivery.EventID,
		Type:       delivery.EventType,
		OccurredAt: pgconv.TimestamptzToTime(delivery.OccurredAt),
		Data:       delivery.Payload,
	})
	if err != nil {
		return DeliveryAttempt{Err: fmt.Errorf("marshal webhook delivery: %w", err)}
	}

	endpoint, err := egress.ParseHTTPS(delivery.Url)
	if err != nil {
		return DeliveryAttempt{Err: fmt.Errorf("validate webhook destination: %w", err)}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.String(), bytes.NewReader(body))
	if err != nil {
		return DeliveryAttempt{Err: fmt.Errorf("create webhook request: %w", err)}
	}
	now := time.Now().UTC()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Leamout-Webhooks/1.0")
	req.Header.Set("X-Leamout-Event", delivery.EventType)
	req.Header.Set("X-Leamout-Event-ID", delivery.EventID.String())
	req.Header.Set("X-Leamout-Timestamp", fmt.Sprintf("%d", now.Unix()))
	req.Header.Set(signatureHeader, sign(delivery.SigningSecret, body, now))

	resp, err := s.client.Do(req)
	if err != nil {
		return DeliveryAttempt{Err: err}
	}
	defer func() { _ = resp.Body.Close() }()

	responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	status := int32(resp.StatusCode)
	bodyText := string(responseBody)
	attempt := DeliveryAttempt{StatusCode: &status, Body: &bodyText}
	if readErr != nil {
		attempt.Err = fmt.Errorf("read webhook response: %w", readErr)
	}
	return attempt
}

func sendTest(c context.Context, endpoint sqlc.WebhookEndpoint) (int, error) {
	body, err := json.Marshal(webhookTestEvent{ID: "test", Type: "webhook.test", OccurredAt: time.Now().UTC(), Data: webhookTestData{Test: true}})
	if err != nil {
		return 0, err
	}
	destination, err := egress.ParseHTTPS(endpoint.Url)
	if err != nil {
		return 0, fmt.Errorf("validate webhook destination: %w", err)
	}
	req, err := http.NewRequestWithContext(c, http.MethodPost, destination.String(), bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Leamout-Webhooks/1.0")
	req.Header.Set("X-Leamout-Event", "webhook.test")
	req.Header.Set("X-Leamout-Timestamp", fmt.Sprintf("%d", now.Unix()))
	req.Header.Set(signatureHeader, sign(endpoint.SigningSecret, body, now))
	resp, err := newWebhookClient().Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBody))
	return resp.StatusCode, nil
}
