package s3

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type testHTTPClient func(*http.Request) (*http.Response, error)

func (f testHTTPClient) Do(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestSDKObjectOperations(t *testing.T) {
	const key = "clip+1.wav"
	const audio = "test recording"
	for _, tc := range []struct {
		name      string
		kms       string
		pathStyle bool
		host      string
		path      string
	}{
		{
			name: "virtual host",
			kms:  "arn:aws:kms:eu-west-2:123456789012:key/12345678-1234-1234-1234-123456789abc",
			host: "recordings.s3.example.com:9443",
			path: "/shared/tenant/clip%2B1.wav",
		},
		{
			name:      "path style",
			pathStyle: true,
			host:      "s3.example.com:9443",
			path:      "/recordings/shared/tenant/clip%2B1.wav",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			methods := []string{http.MethodPut, http.MethodGet, http.MethodDelete}
			calls := 0

			transport := testHTTPClient(func(r *http.Request) (*http.Response, error) {
				t.Helper()
				if calls >= len(methods) || r.Method != methods[calls] {
					t.Fatalf("unexpected operation %d: %s", calls, r.Method)
				}
				calls++

				if r.URL.Host != tc.host || r.URL.EscapedPath() != tc.path {
					t.Fatalf("unexpected request URL: %s", r.URL)
				}
				auth := r.Header.Get("Authorization")
				if !strings.Contains(auth, "Credential=fixture/") ||
					!strings.Contains(auth, "/eu-west-2/s3/aws4_request") {
					t.Fatalf("incorrect signing scope: %s", auth)
				}

				response := &http.Response{
					StatusCode: http.StatusNoContent,
					Header:     make(http.Header),
					Body:       http.NoBody,
					Request:    r,
				}
				switch r.Method {
				case http.MethodPut:
					want := ""
					if tc.kms != "" {
						want = "aws:kms"
					}
					if r.Header.Get("X-Amz-Server-Side-Encryption") != want || r.Header.Get("X-Amz-Server-Side-Encryption-Aws-Kms-Key-Id") != tc.kms {
						t.Fatal("unexpected encryption headers")
					}
					defer r.Body.Close()
					data, err := io.ReadAll(r.Body)
					if err != nil || string(data) != audio || r.ContentLength != int64(len(audio)) {
						t.Fatalf("upload payload or length changed: %q, %d, %v", data, r.ContentLength, err)
					}
					if r.Header.Get("X-Amz-Sdk-Checksum-Algorithm") != "" {
						t.Fatal("SDK added an optional checksum algorithm")
					}
					response.StatusCode = http.StatusOK
				case http.MethodGet:
					response.StatusCode = http.StatusOK
					response.Header.Set("Content-Type", "audio/wav")
					response.Header.Set("Content-Length", strconv.Itoa(len(audio)))
					response.Body = io.NopCloser(strings.NewReader(audio))
				}
				return response, nil
			})

			client, err := newClient(Config{
				Endpoint:     "https://s3.example.com:9443",
				Region:       "eu-west-2",
				AccessKey:    "fixture",
				SecretKey:    "test-secret",
				Bucket:       "recordings",
				ObjectPrefix: "shared/tenant",
				UsePathStyle: tc.pathStyle,
				KMSKeyID:     tc.kms,
			}, transport)
			if err != nil {
				t.Fatal(err)
			}

			if err := client.PutObject(t.Context(), key, "audio/wav", strings.NewReader(audio), int64(len(audio))); err != nil {
				t.Fatal(err)
			}
			object, err := client.GetObject(t.Context(), key)
			if err != nil {
				t.Fatal(err)
			}
			defer object.Body.Close()
			data, err := io.ReadAll(object.Body)
			if err != nil || string(data) != audio || object.ContentType != "audio/wav" ||
				object.ContentLength == nil || *object.ContentLength != int64(len(audio)) {
				t.Fatalf("invalid downloaded object: %q, %v", data, err)
			}
			if err := client.DeleteObject(t.Context(), key); err != nil {
				t.Fatal(err)
			}
			if calls != len(methods) {
				t.Fatalf("received %d requests, want %d", calls, len(methods))
			}
		})
	}
}

func TestSDKObjectErrorOmitsProviderMessage(t *testing.T) {
	client, err := newClient(Config{
		Endpoint:     "https://s3.example.com",
		Region:       "us-east-1",
		AccessKey:    "fixture",
		SecretKey:    "test-secret",
		Bucket:       "recordings",
		UsePathStyle: true,
	}, testHTTPClient(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusForbidden,
			Header:     http.Header{"Content-Type": []string{"application/xml"}},
			Body:       io.NopCloser(strings.NewReader("<Error><Code>AccessDenied</Code><Message>private provider response</Message></Error>")),
			Request:    r,
		}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := client.DeleteObject(t.Context(), "recording.wav"); err == nil || err.Error() != "delete S3 object returned HTTP 403" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestNewRejectsUnsafeEndpointAndPrefix(t *testing.T) {
	base := Config{
		Endpoint:     "https://s3.example.com",
		Region:       "us-east-1",
		AccessKey:    "fixture",
		SecretKey:    "test-secret",
		Bucket:       "recordings",
		UsePathStyle: true,
	}
	for _, endpoint := range []string{
		"http://s3.example.com",
		"https://127.0.0.1",
		"https://169.254.169.254",
		"https://user@s3.example.com",
		"https://s3.example.com/subpath",
		"https://s3.example.com?a=b",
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

func TestRecordingConflictCannotSubstituteOtherAudio(t *testing.T) {
	transport := testHTTPClient(func(r *http.Request) (*http.Response, error) {
		res := &http.Response{Request: r, Header: make(http.Header), StatusCode: 200}
		switch r.Method {
		case http.MethodPut:
			if r.Header.Get("If-None-Match") != "*" {
				t.Fatal("missing create-only precondition")
			}
			res.StatusCode = 412
			res.Body = io.NopCloser(strings.NewReader("<Error><Code>PreconditionFailed</Code></Error>"))
		case http.MethodGet:
			res.Body = io.NopCloser(strings.NewReader("other"))
		default:
			t.Fatal("unexpected operation", r.Method)
		}
		return res, nil
	})
	client, err := newClient(Config{Endpoint: "https://s3.example.com", Region: "us-east-1", AccessKey: "fixture", SecretKey: "fixture", Bucket: "recordings"}, transport)
	if err != nil {
		t.Fatal(err)
	}
	err = client.PutRecording(t.Context(), "call.wav", strings.NewReader("audio"), 5)
	if err == nil || err.Error() != "recording object conflict" {
		t.Fatalf("expected conflict, got %v", err)
	}
}
