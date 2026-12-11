package s3

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestObjectRequestAddressingAndSigningRegion(t *testing.T) {
	for _, tc := range []struct {
		name      string
		pathStyle bool
		host      string
		path      string
	}{
		{"virtual host", false, "recordings.s3.example.com:9443", "/shared/tenant/clip%2B1.wav"},
		{"path style", true, "s3.example.com:9443", "/recordings/shared/tenant/clip%2B1.wav"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := New(Config{
				Endpoint: "https://s3.example.com:9443", Region: "eu-west-2", AccessKey: "fixture",
				SecretKey: "test-secret", Bucket: "recordings", ObjectPrefix: "shared/tenant",
				UsePathStyle: tc.pathStyle,
			})
			if err != nil {
				t.Fatal(err)
			}
			c.now = func() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }
			req, err := c.newRequest(context.Background(), http.MethodGet, "clip+1.wav", nil, emptySHA256, "")
			if err != nil {
				t.Fatal(err)
			}
			if req.URL.Host != tc.host || req.URL.EscapedPath() != tc.path {
				t.Fatalf("unexpected request URL: %s", req.URL)
			}
			if auth := req.Header.Get("Authorization"); !strings.Contains(auth, "Credential=fixture/20260102/eu-west-2/s3/aws4_request") {
				t.Fatalf("wrong signing scope: %s", auth)
			}
		})
	}
}

func TestNewRejectsUnsafeEndpointAndPrefix(t *testing.T) {
	base := Config{
		Endpoint: "https://s3.example.com", Region: "us-east-1", AccessKey: "fixture",
		SecretKey: "test-secret", Bucket: "recordings", UsePathStyle: true,
	}
	for _, endpoint := range []string{
		"http://s3.example.com", "https://127.0.0.1", "https://169.254.169.254",
		"https://user@s3.example.com", "https://s3.example.com/subpath", "https://s3.example.com?a=b",
	} {
		cfg := base
		cfg.Endpoint = endpoint
		if _, err := New(cfg); err == nil {
			t.Errorf("accepted endpoint %s", endpoint)
		}
	}
	base.ObjectPrefix = "shared/../other"
	if _, err := New(base); err == nil {
		t.Fatal("accepted a traversal prefix")
	}
}
