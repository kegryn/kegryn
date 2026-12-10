package opensips

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"encoding/json"
	"github.com/google/uuid"
	"net/url"
)

const (
	CommandListDialogs     = "dialog:list"
	CommandTerminateDialog = "dialog:end_dlg"
)

func (c *Client) ListDialogs(ctx context.Context) (Response, error) {
	return c.Command(ctx, Command{Name: CommandListDialogs})
}

func mustJSON(value string) string { encoded, _ := json.Marshal(value); return string(encoded) }

func (c *Client) TerminateDialog(ctx context.Context, dialogID string) (Response, error) {
	dialogID = strings.TrimSpace(dialogID)
	if dialogID == "" {
		return Response{}, fmt.Errorf("OpenSIPS dialog ID is required")
	}
	return c.Command(ctx, Command{
		Name:   CommandTerminateDialog,
		Params: json.RawMessage(fmt.Sprintf("{\"dialog_id\":%q}", dialogID)),
	})
}

type EventHandler func(context.Context, Event) error

type EventListener struct {
	conn    net.PacketConn
	handler EventHandler
}

func (e Event) Validate() error {
	if strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("OpenSIPS event name is required")
	}
	return nil
}

func (c *Client) SubscribeEvent(ctx context.Context, name, socket string, expires time.Duration) error {
	if err := c.validate(ctx); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	socket = strings.TrimSpace(socket)
	if name == "" || socket == "" || expires < 0 {
		return fmt.Errorf("valid OpenSIPS event name, listener socket, and expiry are required")
	}
	_, err := c.Command(ctx, Command{
		Name:   "evi:subscribe",
		Params: json.RawMessage(fmt.Sprintf("[%s,%s,%d]", mustJSON(name), mustJSON(socket), int64(expires/time.Second))),
	})
	if err != nil {
		return fmt.Errorf("subscribe to OpenSIPS event %q: %w", name, err)
	}
	return nil
}

func (c *Client) ListenEvents(address string, handler EventHandler) (*EventListener, error) {
	if c == nil || handler == nil {
		return nil, fmt.Errorf("OpenSIPS client and event handler are required")
	}
	address = strings.TrimSpace(address)
	if address == "" {
		return nil, fmt.Errorf("OpenSIPS event listener address is required")
	}
	conn, err := net.ListenPacket("udp", address)
	if err != nil {
		return nil, fmt.Errorf("listen for OpenSIPS events on %s: %w", address, err)
	}
	return &EventListener{conn: conn, handler: handler}, nil
}

func (l *EventListener) Serve(ctx context.Context) error {
	if l == nil || l.conn == nil || l.handler == nil || ctx == nil {
		return fmt.Errorf("OpenSIPS event listener and context are required")
	}
	defer func() { _ = l.conn.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = l.conn.Close() })
	defer stop()

	buffer := make([]byte, 65535)
	for {
		n, _, err := l.conn.ReadFrom(buffer)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("read OpenSIPS event datagram: %w", err)
		}
		var notification struct {
			Method string                     `json:"method"`
			Params map[string]json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(buffer[:n], &notification); err != nil {
			return fmt.Errorf("decode OpenSIPS event notification: %w", err)
		}
		event := Event{
			Name:      notification.Method,
			Timestamp: time.Now().UTC(),
			Params:    make(map[string]string, len(notification.Params)),
		}
		for key, value := range notification.Params {
			var text string
			if err := json.Unmarshal(value, &text); err == nil {
				event.Params[key] = text
			} else {
				event.Params[key] = string(value)
			}
		}
		if err := event.Validate(); err != nil {
			return err
		}
		if err := l.handler(ctx, event); err != nil {
			return fmt.Errorf("handle OpenSIPS event %q: %w", event.Name, err)
		}
	}
}

func (l *EventListener) Close() error {
	if l == nil || l.conn == nil {
		return nil
	}
	return l.conn.Close()
}

const (
	CommandOriginate   = "tm:uac_dlg"
	originationSocket  = "udp:127.0.0.1:5069"
	originationNextHop = "sip:127.0.0.1:5069;transport=udp"
)

type OriginateRequest struct {
	CallID          uuid.UUID
	SIPCallID       string
	TrunkID         uuid.UUID
	TrunkEndpointID uuid.UUID
	Destination     string
	CallerID        string
	EndpointHost    string
	EndpointPort    uint16
	Transport       string
	PinnedIP        net.IP
}

type OriginateResult struct {
	SIPCallID string
}

func (c *Client) Originate(ctx context.Context, req OriginateRequest) (OriginateResult, error) {
	if req.CallID == uuid.Nil || req.TrunkID == uuid.Nil || req.TrunkEndpointID == uuid.Nil {
		return OriginateResult{}, fmt.Errorf("call and trunk identifiers are required")
	}
	if strings.TrimSpace(req.SIPCallID) == "" || strings.ContainsAny(req.SIPCallID, "\r\n") {
		return OriginateResult{}, fmt.Errorf("valid SIP Call-ID is required")
	}
	if req.PinnedIP == nil || req.EndpointPort == 0 {
		return OriginateResult{}, fmt.Errorf("pinned endpoint address and port are required")
	}
	host := strings.TrimSpace(req.EndpointHost)
	if host == "" || strings.ContainsAny(host, "\r\n;@ ") {
		return OriginateResult{}, fmt.Errorf("valid trunk endpoint host is required")
	}
	transport := strings.ToLower(strings.TrimSpace(req.Transport))
	switch transport {
	case "udp", "tcp", "tls":
	default:
		return OriginateResult{}, fmt.Errorf("unsupported trunk transport %q", transport)
	}

	toURI, err := outboundURI(req.Destination, host)
	if err != nil {
		return OriginateResult{}, fmt.Errorf("build outbound destination: %w", err)
	}
	fromURI, err := outboundURI(req.CallerID, "kegryn.invalid")
	if err != nil {
		return OriginateResult{}, fmt.Errorf("build outbound caller identity: %w", err)
	}
	pinned := req.PinnedIP.String()
	if net.ParseIP(pinned) == nil {
		return OriginateResult{}, fmt.Errorf("invalid pinned trunk endpoint IP")
	}

	headers := strings.Join([]string{
		"From: <" + fromURI + ">;tag=" + uuid.NewString(),
		"To: <" + toURI + ">",
		"Contact: <sip:kegryn@127.0.0.1:5069>",
		"Call-ID: " + req.SIPCallID,
		"CSeq: 1 INVITE",
		"Max-Forwards: 70",
		"X-Kegryn-Call-ID: " + req.CallID.String(),
		"X-Kegryn-Trunk-ID: " + req.TrunkID.String(),
		"X-Kegryn-Endpoint-ID: " + req.TrunkEndpointID.String(),
		"X-Kegryn-Endpoint-Host: " + host,
		"X-Kegryn-Pinned-IP: " + pinned,
	}, "\r\n") + "\r\n"

	_, err = c.Command(ctx, Command{
		Name:   CommandOriginate,
		Params: json.RawMessage(fmt.Sprintf("{\"method\":%q,\"ruri\":%q,\"headers\":%q,\"next_hop\":%q,\"socket\":%q}", "INVITE", toURI, headers, originationNextHop, originationSocket)),
	})
	if err != nil {
		return OriginateResult{}, fmt.Errorf("submit outbound INVITE to OpenSIPS: %w", err)
	}
	return OriginateResult{SIPCallID: req.SIPCallID}, nil
}

func (c *Client) Hangup(ctx context.Context, sipCallID string) error {
	sipCallID = strings.TrimSpace(sipCallID)
	if sipCallID == "" || strings.ContainsAny(sipCallID, "\r\n") {
		return fmt.Errorf("valid SIP Call-ID is required")
	}
	_, err := c.TerminateDialog(ctx, sipCallID)
	if err != nil {
		return fmt.Errorf("terminate OpenSIPS dialog: %w", err)
	}
	return nil
}

func outboundURI(value, host string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, "\r\n<>") {
		return "", fmt.Errorf("SIP URI is required")
	}
	if strings.HasPrefix(strings.ToLower(value), "sip:") || strings.HasPrefix(strings.ToLower(value), "sips:") {
		parsed, err := url.Parse(value)
		if err != nil || parsed.User == nil || parsed.Host == "" {
			return "", fmt.Errorf("invalid SIP URI")
		}
		return value, nil
	}
	if strings.ContainsAny(value, "@;? ") || strings.Contains(value, ":") {
		return "", fmt.Errorf("invalid SIP address")
	}
	return "sip:" + value + "@" + host, nil
}
