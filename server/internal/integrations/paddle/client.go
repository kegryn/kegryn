package paddle

import (
	"fmt"
	"net/http"
	"time"

	sdk "github.com/PaddleHQ/paddle-go-sdk/v6"
	"github.com/kegryn/kegryn/server/internal/observability"
)

type Client struct {
	*sdk.SDK
	verifier *sdk.WebhookVerifier
}

func NewClient(cfg Config) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	httpClient := &http.Client{
		Timeout: 15 * time.Second,
		Transport: observability.Transport{
			Service: "paddle",
			Base:    http.DefaultTransport,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	var client *sdk.SDK
	var err error
	switch cfg.Environment {
	case "sandbox":
		client, err = sdk.NewSandbox(cfg.APIKey, sdk.WithClient(httpClient))
	case "production":
		client, err = sdk.New(cfg.APIKey, sdk.WithClient(httpClient))
	}
	if err != nil {
		return nil, fmt.Errorf("initialize Paddle SDK: %w", err)
	}
	return &Client{
		SDK:      client,
		verifier: sdk.NewWebhookVerifier(cfg.WebhookSecret),
	}, nil
}

// VerifyWebhook checks the signature and timestamp before the handler decodes the body.
func (c *Client) VerifyWebhook(r *http.Request) bool {
	if c.verifier == nil {
		return false
	}
	ok, err := c.verifier.Verify(r)
	return err == nil && ok
}
