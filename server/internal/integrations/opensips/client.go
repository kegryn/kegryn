package opensips

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"
)

// Client sends JSON-RPC requests to the OpenSIPS Management Interface.
type Client struct {
	endpoint         string
	httpClient       *http.Client
	ownsHTTPClient   bool
	timeout          time.Duration
	maxResponseBytes int
	headers          http.Header
	requestID        atomic.Uint64
}

// NewClient validates the endpoint and initializes an MI HTTP client.
func NewClient(config Config) (*Client, error) {
	normalized, err := config.normalize()
	if err != nil {
		return nil, err
	}
	return &Client{
		endpoint:         normalized.endpoint,
		httpClient:       normalized.httpClient,
		ownsHTTPClient:   normalized.ownsHTTPClient,
		timeout:          normalized.timeout,
		maxResponseBytes: normalized.maxResponseBytes,
		headers:          normalized.headers,
	}, nil
}

// Close releases idle connections only when the client created its HTTP transport.
// It does not invalidate the client or close a caller-owned HTTP client.
func (c *Client) Close() error {
	if c == nil || c.httpClient == nil || !c.ownsHTTPClient {
		return nil
	}
	c.httpClient.CloseIdleConnections()
	return nil
}

func marshalRequest(method string, params any, id uint64) ([]byte, error) {
	return json.Marshal(rpcRequest{JSONRPC: "2.0", Method: method, Params: params, ID: id})
}

func (c *Client) post(ctx context.Context, payload []byte) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create HTTP request: %w", err)
	}
	for name, values := range c.headers {
		for _, value := range values {
			request.Header.Add(name, value)
		}
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", "application/json")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("send HTTP request: %w", err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, int64(c.maxResponseBytes)+1))
	if err != nil {
		return nil, fmt.Errorf("read HTTP response: %w", err)
	}
	if len(body) > c.maxResponseBytes {
		return nil, fmt.Errorf("%w: response exceeds %d bytes", ErrInvalidResponse, c.maxResponseBytes)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, &HTTPError{StatusCode: response.StatusCode, Body: string(body)}
	}
	return body, nil
}

func decodeResponse(body []byte, expectedID uint64) (*rpcResponse, error) {
	var response rpcResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("%w: decode JSON-RPC response: %w", ErrInvalidResponse, err)
	}
	if response.JSONRPC != "2.0" {
		return nil, fmt.Errorf("%w: expected JSON-RPC version 2.0", ErrInvalidResponse)
	}
	if string(bytes.TrimSpace(response.ID)) != strconv.FormatUint(expectedID, 10) {
		return nil, fmt.Errorf("%w: response ID does not match request", ErrInvalidResponse)
	}
	if (response.Error == nil && len(response.Result) == 0) ||
		(response.Error != nil && len(response.Result) != 0) {
		return nil, fmt.Errorf("%w: response must contain exactly one of result or error", ErrInvalidResponse)
	}
	return &response, nil
}

func unmarshalResult(raw json.RawMessage, result any) error {
	return json.Unmarshal(raw, result)
}
