package webhooks

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

var ErrInvalidDeliveryRequest = errors.New("webhooks: invalid delivery request")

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

const (
	deliveryTimeout       = 10 * time.Second
	tlsHandshakeTimeout   = 5 * time.Second
	dialTimeout           = 5 * time.Second
	idleConnectionTimeout = 30 * time.Second
)

type HTTPSender struct {
	client *http.Client
}

func NewHTTPSender() *HTTPSender {
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           safeDialContext,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   tlsHandshakeTimeout,
		ResponseHeaderTimeout: deliveryTimeout,
		IdleConnTimeout:       idleConnectionTimeout,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   10,
		ForceAttemptHTTP2:     true,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   deliveryTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	return &HTTPSender{client: client}
}

func (s *HTTPSender) Send(ctx context.Context, delivery DeliveryRequest) (DeliveryResult, error) {
	if s == nil || s.client == nil {
		return DeliveryResult{}, ErrUnavailable
	}
	if ctx == nil || ctx.Err() != nil {
		return DeliveryResult{}, fmt.Errorf("%w: active context is required", ErrInvalidDeliveryRequest)
	}
	if delivery.DeliveryID == uuid.Nil || delivery.EventID == uuid.Nil ||
		len(delivery.Payload) == 0 || len(delivery.Secret) < 32 {
		return DeliveryResult{}, fmt.Errorf("%w: delivery IDs, payload, and signing secret are required", ErrInvalidDeliveryRequest)
	}
	if err := ValidateEndpointURL(delivery.URL); err != nil {
		return DeliveryResult{}, err
	}

	timestamp := time.Now().UTC()
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		delivery.URL,
		bytes.NewReader(delivery.Payload),
	)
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
		return DeliveryResult{
			StatusCode: response.StatusCode,
		}, fmt.Errorf("webhooks: read delivery response: %w", err)
	}
	if len(body) > MaxResponseBodyBytes {
		body = body[:MaxResponseBodyBytes]
	}
	return DeliveryResult{
		StatusCode: response.StatusCode,
		Body:       string(body),
		Successful: response.StatusCode >= http.StatusOK &&
			response.StatusCode < http.StatusMultipleChoices,
	}, nil
}

func (s *HTTPSender) CloseIdleConnections() {
	if s != nil && s.client != nil {
		s.client.CloseIdleConnections()
	}
}

// safeDialContext resolves the hostname for every new connection and dials the
// resolved public IP directly. This prevents DNS rebinding from reaching
// loopback, private, link-local, or other non-public address ranges.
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
			return nil, errors.New("webhooks: destination IP is not publicly routable")
		}
		return (&net.Dialer{
			Timeout:   dialTimeout,
			KeepAlive: idleConnectionTimeout,
		}).DialContext(
			ctx,
			network,
			net.JoinHostPort(ip.String(), port),
		)
	}

	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("webhooks: resolve endpoint host: %w", err)
	}
	if len(addresses) == 0 {
		return nil, errors.New("webhooks: endpoint host has no addresses")
	}
	for _, candidate := range addresses {
		if !isPublicIP(candidate.IP) {
			return nil, errors.New("webhooks: endpoint host resolves to a non-public address")
		}
	}

	var lastErr error
	for _, candidate := range addresses {
		connection, dialErr := (&net.Dialer{
			Timeout:   dialTimeout,
			KeepAlive: idleConnectionTimeout,
		}).DialContext(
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

var _ DeliverySender = (*HTTPSender)(nil)
