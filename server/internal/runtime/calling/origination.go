package calling

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

func (*Controller) Originate(_ context.Context, req OriginateRequest) (OriginateResult, error) {
	if err := validateOriginationRequest(req); err != nil {
		return OriginateResult{}, &OriginateError{Class: OriginateFailureValidation, Err: err}
	}
	return OriginateResult{}, &OriginateError{
		Class: OriginateFailureInternal,
		Err:   fmt.Errorf("OpenSIPS origination is not configured"),
	}
}

func validateOriginationRequest(req OriginateRequest) error {
	if req.CallID == uuid.Nil {
		return fmt.Errorf("call id is required")
	}
	if req.TrunkID == uuid.Nil {
		return fmt.Errorf("resolved trunk id is required")
	}
	if req.MaxDurationSeconds < 0 {
		return fmt.Errorf("maximum duration cannot be negative")
	}
	if !validPSTNAddress(strings.TrimSpace(req.Destination)) {
		return fmt.Errorf("resolved route destination is invalid")
	}
	callerID := strings.TrimSpace(req.CallerID)
	if callerID != "" && !validPSTNAddress(callerID) {
		return fmt.Errorf("caller id is invalid")
	}
	host := strings.TrimSpace(req.Host)
	if host == "" || strings.ContainsAny(host, " \t\r\n,{}[]") {
		return fmt.Errorf("resolved route host is invalid")
	}
	if req.Port == 0 {
		return fmt.Errorf("resolved route port is required")
	}
	pinnedIP, err := netip.ParseAddr(strings.TrimSpace(req.PinnedIP))
	if err != nil || pinnedIP.Zone() != "" {
		return fmt.Errorf("pinned SIP egress address must be an IP literal")
	}
	switch strings.ToLower(strings.TrimSpace(req.Transport)) {
	case "udp", "tcp", "tls":
	default:
		return fmt.Errorf("resolved route transport is invalid: %q", req.Transport)
	}
	return nil
}

func validPSTNAddress(value string) bool {
	if value == "" || len(value) > 32 {
		return false
	}
	for i, r := range value {
		if i == 0 && r == '+' {
			continue
		}
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return value != "+"
}

func pinnedTrunkURI(req OriginateRequest) (string, error) {
	ip, err := netip.ParseAddr(strings.TrimSpace(req.PinnedIP))
	if err != nil || ip.Zone() != "" {
		return "", fmt.Errorf("pinned SIP egress address must be an IP literal")
	}
	transport := strings.ToLower(strings.TrimSpace(req.Transport))
	if transport != "udp" && transport != "tcp" && transport != "tls" {
		return "", fmt.Errorf("pinned SIP egress transport is invalid")
	}
	return fmt.Sprintf("sip:%s;transport=%s", net.JoinHostPort(ip.Unmap().String(), strconv.Itoa(int(req.Port))), transport), nil
}
