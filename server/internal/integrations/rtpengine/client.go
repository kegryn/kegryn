package rtpengine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

const defaultMaxResponseBytes = 4 << 20

// Config configures the private RTPengine NG UDP connection.
type Config struct {
	Address          string
	Timeout          time.Duration
	MaxResponseBytes int
}

// Client multiplexes RTPengine NG requests over one connected UDP socket.
// The NG control protocol is unauthenticated; keep this client on a trusted
// private network and never expose port 2223 publicly.
type Client struct {
	conn             *net.UDPConn
	timeout          time.Duration
	maxResponseBytes int

	mu      sync.Mutex
	pending map[string]chan packetResult
	closed  chan struct{}
	close   sync.Once
}

type packetResult struct {
	payload []byte
	err     error
}

// NewClient opens a UDP connection to the RTPengine NG control endpoint.
func NewClient(config Config) (*Client, error) {
	if strings.TrimSpace(config.Address) == "" {
		return nil, fmt.Errorf("%w: address is required", ErrInvalidConfig)
	}

	if config.Timeout <= 0 {
		config.Timeout = 3 * time.Second
	}
	if config.MaxResponseBytes <= 0 {
		config.MaxResponseBytes = defaultMaxResponseBytes
	}

	address, err := net.ResolveUDPAddr("udp", config.Address)
	if err != nil {
		return nil, fmt.Errorf("%w: resolve address: %v", ErrInvalidConfig, err)
	}

	conn, err := net.DialUDP("udp", nil, address)
	if err != nil {
		return nil, fmt.Errorf("rtpengine: dial NG endpoint: %w", err)
	}

	client := &Client{
		conn:             conn,
		timeout:          config.Timeout,
		maxResponseBytes: config.MaxResponseBytes,
		pending:          make(map[string]chan packetResult),
		closed:           make(chan struct{}),
	}

	go client.readLoop()

	return client, nil
}

// Close closes the NG socket and releases the response reader.
func (c *Client) Close() error {
	if c == nil {
		return nil
	}

	var err error
	c.close.Do(func() {
		close(c.closed)
		err = c.conn.Close()
	})

	return err
}

// Offer sends an NG offer command.
func (c *Client) Offer(ctx context.Context, request Request) (*Response, error) {
	request.Command = CommandOffer
	return c.Do(ctx, request)
}

// Answer sends an NG answer command.
func (c *Client) Answer(ctx context.Context, request Request) (*Response, error) {
	request.Command = CommandAnswer
	return c.Do(ctx, request)
}

// Delete sends an NG delete command.
func (c *Client) Delete(ctx context.Context, request Request) (*Response, error) {
	request.Command = CommandDelete
	return c.Do(ctx, request)
}

// Query sends an NG query command.
func (c *Client) Query(ctx context.Context, request Request) (*Response, error) {
	request.Command = CommandQuery
	return c.Do(ctx, request)
}

// Do sends one NG command and waits for the matching cookie response.
func (c *Client) Do(ctx context.Context, request Request) (*Response, error) {
	if c == nil {
		return nil, ErrClientClosed
	}
	if ctx == nil {
		return nil, fmt.Errorf("%w: context is required", ErrInvalidRequest)
	}
	if request.Command == "" || strings.TrimSpace(request.CallID) == "" {
		return nil, fmt.Errorf("%w: command and call ID are required", ErrInvalidRequest)
	}

	select {
	case <-c.closed:
		return nil, ErrClientClosed
	default:
	}

	fields := make(map[string]any, len(request.Additional)+6)
	fields["command"] = string(request.Command)
	fields["call-id"] = request.CallID

	if request.FromTag != "" {
		fields["from-tag"] = request.FromTag
	}
	if request.ToTag != "" {
		fields["to-tag"] = request.ToTag
	}
	if request.ViaBranch != "" {
		fields["via-branch"] = request.ViaBranch
	}
	if request.SDP != "" {
		fields["sdp"] = request.SDP
	}

	for key, value := range request.Additional {
		if key == "" || key == "command" || key == "call-id" {
			return nil, fmt.Errorf("%w: invalid additional field %q", ErrInvalidRequest, key)
		}
		fields[key] = value
	}

	payload, err := encodeBencode(fields)
	if err != nil {
		return nil, fmt.Errorf("%w: encode request: %v", ErrInvalidRequest, err)
	}

	cookie, err := newCookie()
	if err != nil {
		return nil, fmt.Errorf("rtpengine: generate transaction cookie: %w", err)
	}

	responseCh := make(chan packetResult, 1)

	c.mu.Lock()
	select {
	case <-c.closed:
		c.mu.Unlock()
		return nil, ErrClientClosed
	default:
	}
	c.pending[cookie] = responseCh
	c.mu.Unlock()

	packet := append([]byte(cookie+" "), payload...)
	if _, err := c.conn.Write(packet); err != nil {
		c.removePending(cookie)
		return nil, fmt.Errorf("rtpengine: write NG request: %w", err)
	}

	timer := time.NewTimer(c.timeout)
	defer timer.Stop()

	select {
	case result := <-responseCh:
		if result.err != nil {
			return nil, result.err
		}

		decoded, err := decodeBencode(result.payload)
		if err != nil {
			return nil, err
		}

		responseFields, ok := decoded.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: expected dictionary", ErrInvalidResponse)
		}

		response := &Response{Fields: responseFields}
		response.Result, _ = responseFields["result"].(string)
		response.SDP, _ = responseFields["sdp"].(string)

		if response.Result != "ok" {
			reason, _ := responseFields["error-reason"].(string)
			if reason == "" {
				reason = response.Result
			}
			return response, fmt.Errorf("%w: %s", ErrCommandFailed, reason)
		}

		return response, nil

	case <-ctx.Done():
		c.removePending(cookie)
		return nil, ctx.Err()

	case <-timer.C:
		c.removePending(cookie)
		return nil, fmt.Errorf(
			"rtpengine: NG command %q timed out after %s",
			request.Command,
			c.timeout,
		)

	case <-c.closed:
		c.removePending(cookie)
		return nil, ErrClientClosed
	}
}

func (c *Client) readLoop() {
	buffer := make([]byte, c.maxResponseBytes+9)

	for {
		n, _, err := c.conn.ReadFromUDP(buffer)
		if err != nil {
			select {
			case <-c.closed:
				return
			default:
				c.failPending(fmt.Errorf("rtpengine: read NG response: %w", err))
				return
			}
		}

		packet := buffer[:n]
		separator := strings.IndexByte(string(packet), ' ')
		if separator != 8 {
			continue
		}

		cookie := string(packet[:separator])
		if _, err := hex.DecodeString(cookie); err != nil {
			continue
		}

		payload := append([]byte(nil), packet[separator+1:]...)

		c.mu.Lock()
		responseCh := c.pending[cookie]
		delete(c.pending, cookie)
		c.mu.Unlock()

		if responseCh != nil {
			responseCh <- packetResult{payload: payload}
		}
	}
}

func (c *Client) removePending(cookie string) {
	c.mu.Lock()
	delete(c.pending, cookie)
	c.mu.Unlock()
}

func (c *Client) failPending(err error) {
	c.mu.Lock()
	pending := c.pending
	c.pending = make(map[string]chan packetResult)
	c.mu.Unlock()

	for _, responseCh := range pending {
		responseCh <- packetResult{err: err}
	}
}

func newCookie() (string, error) {
	var raw [4]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}

	return hex.EncodeToString(raw[:]), nil
}
