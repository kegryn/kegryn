package opensips

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultEndpointPath     = "/mi"
	defaultRequestTimeout   = 5 * time.Second
	defaultMaxResponseBytes = 4 << 20
)

// Config configures access to the private OpenSIPS Management Interface.
type Config struct {
	// Endpoint is the complete MI URL, for example http://172.30.8.10:8888/mi.
	// When the URL has no path, /mi is used.
	Endpoint         string
	Timeout          time.Duration
	MaxResponseBytes int
	// Headers are added to each request. Content-Type and Accept are managed by the client.
	Headers http.Header
	// HTTPClient optionally supplies a custom transport, including TLS configuration.
	HTTPClient *http.Client
}

type clientConfig struct {
	endpoint         string
	timeout          time.Duration
	maxResponseBytes int
	headers          http.Header
	httpClient       *http.Client
	ownsHTTPClient   bool
}

func (config Config) normalize() (clientConfig, error) {
	endpoint := strings.TrimSpace(config.Endpoint)
	if endpoint == "" {
		return clientConfig{}, fmt.Errorf("%w: endpoint is required", ErrInvalidConfig)
	}

	parsed, err := url.Parse(endpoint)
	if err != nil {
		return clientConfig{}, fmt.Errorf("%w: parse endpoint: %v", ErrInvalidConfig, err)
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
		return clientConfig{}, fmt.Errorf("%w: endpoint must be an absolute HTTP(S) URL without userinfo or fragment", ErrInvalidConfig)
	}
	if parsed.Path == "" || parsed.Path == "/" {
		parsed.Path = defaultEndpointPath
	}
	if config.Timeout < 0 {
		return clientConfig{}, fmt.Errorf("%w: timeout cannot be negative", ErrInvalidConfig)
	}
	if config.MaxResponseBytes < 0 {
		return clientConfig{}, fmt.Errorf("%w: maximum response size cannot be negative", ErrInvalidConfig)
	}

	timeout := config.Timeout
	if timeout == 0 {
		timeout = defaultRequestTimeout
	}
	maxResponseBytes := config.MaxResponseBytes
	if maxResponseBytes == 0 {
		maxResponseBytes = defaultMaxResponseBytes
	}

	httpClient := config.HTTPClient
	ownsHTTPClient := httpClient == nil
	if httpClient == nil {
		httpClient = &http.Client{
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}

	return clientConfig{
		endpoint:         parsed.String(),
		timeout:          timeout,
		maxResponseBytes: maxResponseBytes,
		headers:          config.Headers.Clone(),
		httpClient:       httpClient,
		ownsHTTPClient:   ownsHTTPClient,
	}, nil
}
