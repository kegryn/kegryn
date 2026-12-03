package webhooks

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

var ErrInvalidDeliveryConfig = errors.New("webhooks: invalid delivery configuration")

type DeliveryRequest struct {
	DeliveryID uuid.UUID
	EventID    uuid.UUID
	URL        string
	Payload    []byte
	Secret     []byte
}

type DeliveryResult struct {
	StatusCode int
	Body       string
	Successful bool
}

type DeliverySender interface {
	Send(context.Context, DeliveryRequest) (DeliveryResult, error)
}

type HTTPSender struct {
	client  *http.Client
	timeout time.Duration
}

func NewHTTPSender(timeout time.Duration) (*HTTPSender, error) {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           publicHTTPSDialer().DialContext,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: timeout,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   10,
		ForceAttemptHTTP2:     true,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return &HTTPSender{client: client, timeout: timeout}, nil
}

func (s *HTTPSender) Send(ctx context.Context, delivery DeliveryRequest) (DeliveryResult, error) {
	if s == nil || s.client == nil {
		return DeliveryResult{}, ErrUnavailable
	}
	if ctx == nil || ctx.Err() != nil {
		return DeliveryResult{}, fmt.Errorf("%w: active context is required", ErrInvalidDeliveryConfig)
	}
	if delivery.DeliveryID == uuid.Nil || delivery.EventID == uuid.Nil ||
		len(delivery.Payload) == 0 || len(delivery.Secret) < 32 {
		return DeliveryResult{}, fmt.Errorf("%w: delivery IDs, payload, and signing secret are required", ErrInvalidDeliveryConfig)
	}
	if err := ValidateEndpointURL(delivery.URL); err != nil {
		return DeliveryResult{}, err
	}

	timestamp := time.Now().UTC()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, delivery.URL, strings.NewReader(string(delivery.Payload)))
	if err != nil {
		return DeliveryResult{}, fmt.Errorf("webhooks: create delivery request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "Kegryn-Webhooks/1.0")
	request.Header.Set(EventIDHeader, delivery.EventID.String())
	request.Header.Set(DeliveryIDHeader, delivery.DeliveryID.String())
	request.Header.Set(TimestampHeader, strconv.FormatInt(timestamp.Unix(), 10))
	request.Header.Set(SignatureHeader, SignPayload(delivery.Secret, delivery.Payload, timestamp))

	response, err := s.client.Do(request)
	if err != nil {
		return DeliveryResult{}, fmt.Errorf("webhooks: send delivery %s: %w", delivery.DeliveryID, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, MaxResponseBodyBytes+1))
	if err != nil {
		return DeliveryResult{StatusCode: response.StatusCode}, fmt.Errorf("webhooks: read delivery response: %w", err)
	}
	if len(body) > MaxResponseBodyBytes {
		body = body[:MaxResponseBodyBytes]
	}
	return DeliveryResult{
		StatusCode: response.StatusCode,
		Body:       string(body),
		Successful: response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices,
	}, nil
}

func (s *HTTPSender) CloseIdleConnections() {
	if s != nil && s.client != nil {
		s.client.CloseIdleConnections()
	}
}

func publicHTTPSDialer() *net.Dialer {
	return &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
}

// safeDialContext resolves the hostname for every new connection and dials the
// resolved public IP directly. This prevents a DNS change between validation
// and connect from redirecting the request into a private network.
func safeDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, fmt.Errorf("webhooks: invalid destination: %w", err)
	}
	if port != "443" {
		return nil, fmt.Errorf("webhooks: destination port %q is not allowed", port)
	}
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicIP(ip) {
			return nil, fmt.Errorf("webhooks: destination IP is not publicly routable")
		}
		return publicHTTPSDialer().DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
	}

	resolver := net.DefaultResolver
	addresses, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("webhooks: resolve endpoint host: %w", err)
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("webhooks: endpoint host has no addresses")
	}
	for _, candidate := range addresses {
		if !isPublicIP(candidate.IP) {
			return nil, fmt.Errorf("webhooks: endpoint host resolves to a non-public address")
		}
	}
	var lastErr error
	for _, candidate := range addresses {
		connection, dialErr := publicHTTPSDialer().DialContext(
			ctx,
			network,
			net.JoinHostPort(candidate.IP.String(), port),
		)
		if dialErr == nil {
			return connection, nil
		}
		lastErr = dialErr
	}
	return nil, fmt.Errorf("webhooks: connect to endpoint: %w", lastErr)
}

func (s *HTTPSender) validateClient() error {
	if s == nil || s.client == nil || s.timeout <= 0 {
		return ErrInvalidDeliveryConfig
	}
	return nil
}

var _ = url.URL{}
