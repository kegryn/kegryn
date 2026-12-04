package opensips

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

const (
	CommandOriginate = "tm:uac_dlg"
	originationSocket = "udp:127.0.0.1:5069"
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
		Name: CommandOriginate,
		Params: map[string]any{
			"method":   "INVITE",
			"ruri":     toURI,
			"headers":  headers,
			"next_hop": originationNextHop,
			"socket":   originationSocket,
		},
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

func endpointURI(ip net.IP, port uint16, transport string) string {
	scheme := "sip"
	if transport == "tls" {
		scheme = "sips"
	}
	return scheme + ":" + net.JoinHostPort(ip.String(), strconv.Itoa(int(port))) + ";transport=" + transport
}
