package trunks

import (
	"bufio"
	"strings"
	"testing"
)

func TestCarrierStreamHealth(t *testing.T) {
	const provisional = "SIP/2.0 100 Trying\r\nContent-Length: 0\r\n\r\n"
	for _, tc := range []struct {
		final   string
		healthy bool
	}{
		{"200 OK", true},
		{"401 Unauthorized", true},
		{"407 Proxy Authentication Required", true},
		{"408 Request Timeout", false},
		{"429 Too Many Requests", false},
		{"503 Service Unavailable", false},
		{"invalid", false},
	} {
		t.Run(tc.final, func(t *testing.T) {
			stream := provisional + "SIP/2.0 " + tc.final + "\r\n\r\n"
			_, err := readSIPStatus(bufio.NewReader(strings.NewReader(stream)))
			if (err == nil) != tc.healthy {
				t.Fatalf("unexpected probe result %v", err)
			}
		})
	}
	if _, err := readSIPStatus(bufio.NewReader(strings.NewReader(provisional))); err == nil {
		t.Fatal("provisional response marked carrier healthy")
	}
}
