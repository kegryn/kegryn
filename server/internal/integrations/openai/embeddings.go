package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/kegryn/kegryn/server/internal/observability"
)

const (
	EmbeddingModel      = "text-embedding-3-small"
	EmbeddingDimensions = 1536
)

type Embeddings struct {
	key  string
	http *http.Client
}

func NewEmbeddings(key string) *Embeddings {
	return &Embeddings{
		key: key,
		http: &http.Client{
			Timeout:       10 * time.Second,
			Transport:     observability.Transport{Service: "openai", Base: http.DefaultTransport},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (e *Embeddings) Embed(ctx context.Context, input []string) ([][]float32, error) {
	payload, err := json.Marshal(struct {
		Model string   `json:"model"`
		Input []string `json:"input"`
	}{EmbeddingModel, input})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, "https://api.openai.com/v1/embeddings", bytes.NewReader(payload),
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+e.key)
	req.Header.Set("Content-Type", "application/json")
	res, err := e.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request embeddings: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embeddings returned HTTP %d", res.StatusCode)
	}
	var result struct {
		Data []struct {
			Index     *int      `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode embeddings: %w", err)
	}
	if len(result.Data) != len(input) {
		return nil, fmt.Errorf("unexpected embedding count")
	}
	vectors := make([][]float32, len(input))
	for _, item := range result.Data {
		if item.Index == nil || *item.Index < 0 || *item.Index >= len(vectors) ||
			vectors[*item.Index] != nil || len(item.Embedding) != EmbeddingDimensions {
			return nil, fmt.Errorf("invalid embedding position or dimensions")
		}
		vectors[*item.Index] = item.Embedding
	}
	return vectors, nil
}
