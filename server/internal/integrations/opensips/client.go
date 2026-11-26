// Package opensips provides the Go integration with the OpenSIPS Management Interface.
package opensips

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	defaultEndpointPath    = "/mi"
	defaultRequestTimeout  = 5 * time.Second
	defaultMaxResponseSize = 4 << 20
)

// Config configures the private OpenSIPS Management Interface endpoint.
type Config struct {
	// Endpoint is the complete MI HTTP URL, for example http://opensips:8888/mi.
	// If the URL has no path, the default OpenSIPS MI path (/mi) is used.
	Endpoint string
	Timeout time.Duration
	MaxResponseBytes int
	// Headers are additional headers sent with every management request.
	Headers http.Header
	// HTTPClient optionally supplies a client with custom TLS or transport settings.
	HTTPClient *http.Client
}

// Client sends JSON-RPC requests to the OpenSIPS Management Interface.
type Client struct {
	endpoint string
	httpClient *http.Client
	timeout time.Duration
	maxResponseSize int
	headers http.Header
	requestID atomic.Uint64
}

// NewClient validates the endpoint and initializes an MI HTTP client.
// It does not enable or expose the MI transport in the OpenSIPS process.
func NewClient(config Config) (*Client, error) {
	endpoint := strings.TrimSpace(config.Endpoint)
	if endpoint == "" {
		return nil, fmt.Errorf("%w: endpoint is required", ErrInvalidConfig)
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("%w: parse endpoint: %v", ErrInvalidConfig, err)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" ||
		parsed.User != nil || parsed.Fragment != "" {
		return nil, fmt.Errorf("%w: endpoint must be an absolute HTTP(S) URL without userinfo or fragment", ErrInvalidConfig)
	}
	if parsed.Path == "" || parsed.Path == "/" {
		parsed.Path = defaultEndpointPath
	}
	if config.MaxResponseBytes < 0 {
		return nil, fmt.Errorf("%w: maximum response size cannot be negative", ErrInvalidConfig)
	}
	if config.Timeout <= 0 {
		config.Timeout = defaultRequestTimeout
	}
	if config.MaxResponseBytes == 0 {
		config.MaxResponseBytes = defaultMaxResponseSize
	}

	httpClient := config.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}

	return &Client{
		endpoint: parsed.String(),
		httpClient: httpClient,
		timeout: config.Timeout,
		maxResponseSize: config.MaxResponseBytes,
		headers: config.Headers.Clone(),
	}, nil
}

// Call executes one OpenSIPS MI command using JSON-RPC 2.0.
// params may be an array or object, as required by the MI command.
// If result is non-nil, the JSON-RPC result is decoded into it.
func (c *Client) Call(ctx context.Context, method string, params any, result any) error {
	if c == nil || c.httpClient == nil {
		return ErrClientClosed
	}
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidRequest)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(method) == "" || strings.TrimSpace(method) != method {
		return fmt.Errorf("%w: method is required and must not contain surrounding whitespace", ErrInvalidRequest)
	}

	requestID := c.requestID.Add(1)
	payload, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		Method: method,
		Params: params,
		ID: requestID,
	})
	if err != nil {
		return fmt.Errorf("%w: encode request: %v", ErrInvalidRequest, err)
	}

	requestCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("%w: create HTTP request: %v", ErrInvalidRequest, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	for name, values := range c.headers {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}

	httpResponse, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("opensips: MI request %q: %w", method, err)
	}
	defer httpResponse.Body.Close()

	body, err := io.ReadAll(io.LimitReader(httpResponse.Body, int64(c.maxResponseSize)+1))
	if err != nil {
		return fmt.Errorf("opensips: read MI response for %q: %w", method, err)
	}
	if len(body) > c.maxResponseSize {
		return fmt.Errorf("%w: response exceeds %d bytes", ErrInvalidResponse, c.maxResponseSize)
	}
	if httpResponse.StatusCode < http.StatusOK || httpResponse.StatusCode >= http.StatusMultipleChoices {
		return &HTTPError{StatusCode: httpResponse.StatusCode, Body: string(body)}
	}

	var response rpcResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return fmt.Errorf("%w: decode JSON-RPC response: %v", ErrInvalidResponse, err)
	}
	if response.JSONRPC != "2.0" {
		return fmt.Errorf("%w: expected JSON-RPC version 2.0", ErrInvalidResponse)
	}
	if string(bytes.TrimSpace(response.ID)) != strconv.FormatUint(requestID, 10) {
		return fmt.Errorf("%w: response ID does not match request", ErrInvalidResponse)
	}
	if response.Error != nil {
		return response.Error
	}
	if len(response.Result) == 0 {
		return fmt.Errorf("%w: response contains neither result nor error", ErrInvalidResponse)
	}
	if result != nil {
		if err := json.Unmarshal(response.Result, result); err != nil {
			return fmt.Errorf("%w: decode result for %q: %v", ErrInvalidResponse, method, err)
		}
	}
	return nil
}

// Ping checks whether OpenSIPS can execute the core ps management command.
func (c *Client) Ping(ctx context.Context) error {
	if err := c.Call(ctx, "ps", nil, nil); err != nil {
		return fmt.Errorf("opensips: management interface health check: %w", err)
	}
	return nil
}

// GetStatistics retrieves OpenSIPS statistics matching the supplied prefixes.
// With no prefixes, the MI command returns all available statistics.
func (c *Client) GetStatistics(ctx context.Context, prefixes ...string) (map[string]any, error) {
	var statistics map[string]any
	var params any
	if len(prefixes) > 0 {
		params = [][]string{prefixes}
	}
	if err := c.Call(ctx, "get_statistics", params, &statistics); err != nil {
		return nil, err
	}
	return statistics, nil
}

// Close releases idle connections maintained by the underlying HTTP transport.
func (c *Client) Close() error {
	if c == nil || c.httpClient == nil {
		return nil
	}
	c.httpClient.CloseIdleConnections()
	return nil
}
