package opensips

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/kegryn/kegryn/server/internal/observability"
)

type Client struct {
	httpClient *http.Client
	baseURL    string
	requestID  atomic.Uint64
}

func New(ctx context.Context, cfg Config) (*Client, error) {
	if ctx == nil {
		return nil, fmt.Errorf("OpenSIPS context is required")
	}

	endpoint, err := url.Parse(strings.TrimSpace(cfg.URL))
	if err != nil || endpoint.Scheme == "" || endpoint.Host == "" {
		return nil, fmt.Errorf("valid OpenSIPS MI URL is required")
	}
	if endpoint.Path == "" || endpoint.Path == "/" {
		endpoint.Path = "/mi"
	}
	if cfg.ConnectTimeout <= 0 {
		cfg.ConnectTimeout = 5 * time.Second
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = 5 * time.Second
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	dialer := &net.Dialer{
		Timeout: cfg.ConnectTimeout,
	}
	transport.DialContext = dialer.DialContext

	httpClient := &http.Client{
		Transport: observability.Transport{
			Service: "opensips",
			Base:    transport,
		},
		Timeout: cfg.RequestTimeout,
	}

	return &Client{
		httpClient: httpClient,
		baseURL:    endpoint.String(),
	}, nil
}

func (c *Client) Command(ctx context.Context, command Command) (Response, error) {
	if err := c.validate(ctx); err != nil {
		return Response{}, err
	}
	if err := command.Validate(); err != nil {
		return Response{}, err
	}

	payload, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		Method:  command.Name,
		Params:  command.Params,
		ID:      c.requestID.Add(1),
	})
	if err != nil {
		return Response{}, fmt.Errorf("encode OpenSIPS MI request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.baseURL,
		bytes.NewReader(payload),
	)
	if err != nil {
		return Response{}, fmt.Errorf("create OpenSIPS MI request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")

	// tm:uac_dlg waits for the final response. Allow the edge's 30s
	// INVITE timer and a digest challenge without extending other MI calls.
	client := c.httpClient
	if command.Name == CommandOriginate && client.Timeout < 40*time.Second {
		client = &http.Client{
			Transport: client.Transport,
			Timeout:   40 * time.Second,
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return Response{}, fmt.Errorf("execute OpenSIPS MI command %q: %w", command.Name, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return Response{}, fmt.Errorf(
			"OpenSIPS MI command %q returned HTTP %d",
			command.Name,
			resp.StatusCode,
		)
	}

	var result Response
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return Response{}, fmt.Errorf("decode OpenSIPS MI response: %w", err)
	}
	if err := result.Validate(); err != nil {
		return Response{}, err
	}

	return result, nil
}

func (c *Client) Close() error {
	if c != nil && c.httpClient != nil {
		c.httpClient.CloseIdleConnections()
	}

	return nil
}

func (c *Client) validate(ctx context.Context) error {
	if c == nil || c.httpClient == nil || c.baseURL == "" {
		return fmt.Errorf("OpenSIPS client is nil")
	}
	if ctx == nil {
		return fmt.Errorf("OpenSIPS context is required")
	}

	return nil
}
