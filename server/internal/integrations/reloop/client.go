package reloop

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/kegryn/kegryn/server/internal/observability"
	sdk "github.com/reloop-labs/reloop-go/v2"
)

type Client struct {
	options sdk.ClientOptions
	from    string
}

func NewClient(key, from string) (*Client, error) {
	from = strings.TrimSpace(from)
	if _, err := mail.ParseAddress(from); err != nil || strings.ContainsAny(from, "\r\n") {
		return nil, errors.New("invalid RELOOP_FROM")
	}
	if strings.TrimSpace(key) == "" {
		return nil, errors.New("missing RELOOP_KEY")
	}
	return &Client{
		options: sdk.ClientOptions{APIKey: strings.TrimSpace(key)},
		from:    from,
	}, nil
}

// Mail.Send in v2.0.1 does not take a context. Scope its transport to one
// send while sharing the standard connection pool across deliveries.
type transport struct {
	ctx context.Context
}

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) {
	return (observability.Transport{
		Service: "reloop",
		Base:    http.DefaultTransport,
	}).RoundTrip(r.WithContext(t.ctx))
}

func (c *Client) Send(ctx context.Context, to, subject, html string) (string, error) {
	client, err := sdk.NewClient(c.options)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	client.SetHTTPClient(&http.Client{
		Transport: transport{ctx},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	})
	result, err := client.Mail.Send(sdk.SendMailParams{
		From:    c.from,
		To:      []string{to},
		Subject: subject,
		HTML:    &html,
	})
	if err != nil {
		var api *sdk.APIError
		if errors.As(err, &api) && (api.Status == 400 || api.Status == 413 || api.Status == 422) {
			return "", ErrRejected
		}
		return "", errors.New("reloop send failed")
	}
	id := strings.TrimSpace(result.MessageID)
	if id == "" {
		id = strings.TrimSpace(result.ID)
	}
	if !result.Success || id == "" {
		return "", errors.New("unconfirmed reloop delivery")
	}
	return id, nil
}
