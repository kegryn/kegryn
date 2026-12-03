package webhooks

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
)

var eventNamePattern = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*$`)

func validEventName(value string) bool {
	return value == strings.TrimSpace(value) && eventNamePattern.MatchString(value)
}

// ValidateEndpointURL performs registration-time URL checks. DNS results are
// checked again by the delivery transport immediately before each connection.
func ValidateEndpointURL(raw string) error {
	parsed, err := url.ParseRequestURI(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("%w: URL is malformed", ErrInvalidEndpoint)
	}
	if parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil {
		return fmt.Errorf("%w: endpoint URL must be an HTTPS URL without user information", ErrInvalidEndpoint)
	}
	if parsed.Fragment != "" {
		return fmt.Errorf("%w: URL fragments are not allowed", ErrInvalidEndpoint)
	}
	if port := parsed.Port(); port != "" && port != "443" {
		return fmt.Errorf("%w: endpoint URL must use port 443", ErrInvalidEndpoint)
	}
	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return fmt.Errorf("%w: local network hostnames are not allowed", ErrInvalidEndpoint)
	}
	if ip := net.ParseIP(host); ip != nil && !isPublicIP(ip) {
		return fmt.Errorf("%w: endpoint IP address is not publicly routable", ErrInvalidEndpoint)
	}
	return nil
}

func isPublicIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		return !v4.IsLoopback() && !v4.IsPrivate() && !v4.IsLinkLocalUnicast() &&
			!v4.IsUnspecified() && !v4.IsMulticast()
	}
	return true
}
