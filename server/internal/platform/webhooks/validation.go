package webhooks

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strings"
)

var (
	eventNamePattern  = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*$`)
	nonPublicNetworks = parseCIDRs(
		"0.0.0.0/8",
		"100.64.0.0/10",
		"192.0.0.0/24",
		"192.0.2.0/24",
		"192.88.99.0/24",
		"198.18.0.0/15",
		"198.51.100.0/24",
		"203.0.113.0/24",
		"240.0.0.0/4",
		"2001:db8::/32",
		"2001:10::/28",
	)
)

func parseCIDRs(values ...string) []*net.IPNet {
	networks := make([]*net.IPNet, 0, len(values))
	for _, value := range values {
		_, network, err := net.ParseCIDR(value)
		if err == nil {
			networks = append(networks, network)
		}
	}
	return networks
}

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
	if ip == nil {
		return false
	}
	if ipv4 := ip.To4(); ipv4 != nil {
		ip = ipv4
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() ||
		ip.IsMulticast() {
		return false
	}
	for _, network := range nonPublicNetworks {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}
