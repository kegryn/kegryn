package embeddings

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/kegryn/kegryn/server/internal/observability"
)

const (
	Model      = "nomic-ai/nomic-embed-text-v1.5-Q"
	Revision   = "e9b6763023c676ca8431644204f50c2b100d9aab"
	Dimensions = 768
	BatchSize  = 8
)

type contract struct {
	Model      string `json:"model"`
	Revision   string `json:"revision"`
	Dimensions int    `json:"dimensions"`
}

var expected = contract{Model: Model, Revision: Revision, Dimensions: Dimensions}

type Client struct {
	endpoint string
	http     *http.Client
}

func New(address string) (*Client, error) {
	endpoint, err := url.Parse("http://" + address)
	if err != nil || endpoint.Host != address || endpoint.User != nil {
		return nil, fmt.Errorf("knowledge embedding address must be a host and port")
	}
	host, portText, err := net.SplitHostPort(endpoint.Host)
	port, portErr := strconv.Atoi(portText)
	if err != nil || host == "" || portErr != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("knowledge embedding address must be a host and port")
	}
	endpoint.Path = "/v1/embeddings"
	transport := &http.Transport{
		DialContext:         (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
		MaxIdleConnsPerHost: 2,
		IdleConnTimeout:     30 * time.Second,
	}
	return &Client{
		endpoint: endpoint.String(),
		http: &http.Client{
			Timeout:       10 * time.Second,
			Transport:     observability.Transport{Service: "knowledge_embeddings", Base: transport},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (c *Client) Documents(ctx context.Context, docs []string) ([][]float32, error) {
	return c.embed(ctx, "document", docs)
}

func (c *Client) Query(ctx context.Context, query string) ([]float32, error) {
	vectors, err := c.embed(ctx, "query", []string{query})
	if err != nil {
		return nil, err
	}
	return vectors[0], nil
}

func (c *Client) embed(ctx context.Context, task string, texts []string) ([][]float32, error) {
	payload, err := json.Marshal(struct {
		contract
		Task  string   `json:"task"`
		Texts []string `json:"texts"`
	}{expected, task, texts})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request knowledge embeddings: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("knowledge embedding service returned HTTP %d", res.StatusCode)
	}
	var result struct {
		contract
		Vectors [][]float32 `json:"vectors"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 256<<10)).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode knowledge embeddings: %w", err)
	}
	if result.contract != expected || len(result.Vectors) != len(texts) {
		return nil, fmt.Errorf("knowledge embedding response does not match the model contract")
	}
	for _, vector := range result.Vectors {
		if len(vector) != Dimensions {
			return nil, fmt.Errorf("knowledge embedding vector has unexpected dimensions")
		}
	}
	return result.Vectors, nil
}
