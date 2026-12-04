package rustfs

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const region = "us-east-1"

type Config struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
}

type Client struct {
	endpoint *url.URL
	access   string
	secret   string
	bucket   string
	http     *http.Client
	now      func() time.Time
}

func New(config Config) (*Client, error) {
	endpoint, err := url.Parse(strings.TrimRight(strings.TrimSpace(config.Endpoint), "/"))
	if err != nil || endpoint.Host == "" || (endpoint.Scheme != "http" && endpoint.Scheme != "https") {
		return nil, fmt.Errorf("RustFS endpoint must be an absolute HTTP(S) URL")
	}
	if strings.TrimSpace(config.AccessKey) == "" || strings.TrimSpace(config.SecretKey) == "" {
		return nil, fmt.Errorf("RustFS access and secret keys are required")
	}
	if strings.TrimSpace(config.Bucket) == "" {
		return nil, fmt.Errorf("RustFS bucket is required")
	}

	return &Client{
		endpoint: endpoint,
		access:   strings.TrimSpace(config.AccessKey),
		secret:   strings.TrimSpace(config.SecretKey),
		bucket:   strings.TrimSpace(config.Bucket),
		http:     &http.Client{Timeout: 2 * time.Minute},
		now:      time.Now,
	}, nil
}

func (c *Client) EnsureBucket(ctx context.Context) error {
	request, err := c.newRequest(ctx, http.MethodHead, "", nil, emptySHA256, "")
	if err != nil {
		return err
	}
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("check RustFS bucket: %w", err)
	}
	_ = response.Body.Close()
	if response.StatusCode == http.StatusOK {
		return nil
	}
	if response.StatusCode != http.StatusNotFound {
		return fmt.Errorf("check RustFS bucket returned %s", response.Status)
	}

	request, err = c.newRequest(ctx, http.MethodPut, "", nil, emptySHA256, "")
	if err != nil {
		return err
	}
	response, err = c.http.Do(request)
	if err != nil {
		return fmt.Errorf("create RustFS bucket: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK || response.StatusCode == http.StatusCreated ||
		response.StatusCode == http.StatusConflict {
		return nil
	}
	return responseError("create RustFS bucket", response)
}

func (c *Client) PutObject(
	ctx context.Context,
	key string,
	contentType string,
	body io.ReadSeeker,
	size int64,
) error {
	if err := validateKey(key); err != nil {
		return err
	}
	if body == nil || size <= 0 {
		return fmt.Errorf("RustFS object body and positive size are required")
	}

	hash := sha256.New()
	if _, err := io.Copy(hash, body); err != nil {
		return fmt.Errorf("hash RustFS object: %w", err)
	}
	if _, err := body.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind RustFS object: %w", err)
	}

	payloadHash := hex.EncodeToString(hash.Sum(nil))
	request, err := c.newRequest(ctx, http.MethodPut, key, body, payloadHash, contentType)
	if err != nil {
		return err
	}
	request.ContentLength = size
	return c.do(request)
}

func (c *Client) DeleteObject(ctx context.Context, key string) error {
	if err := validateKey(key); err != nil {
		return err
	}
	request, err := c.newRequest(
		ctx,
		http.MethodDelete,
		key,
		nil,
		emptySHA256,
		"",
	)
	if err != nil {
		return err
	}
	return c.do(request)
}

func (c *Client) GetObject(ctx context.Context, key string) (*http.Response, error) {
	if err := validateKey(key); err != nil {
		return nil, err
	}
	request, err := c.newRequest(
		ctx,
		http.MethodGet,
		key,
		nil,
		emptySHA256,
		"",
	)
	if err != nil {
		return nil, err
	}
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("get RustFS object: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		defer response.Body.Close()
		return nil, responseError("get RustFS object", response)
	}
	return response, nil
}

func (c *Client) newRequest(
	ctx context.Context,
	method string,
	key string,
	body io.Reader,
	payloadHash string,
	contentType string,
) (*http.Request, error) {
	objectURL := *c.endpoint
	objectURL.Path = strings.TrimRight(objectURL.Path, "/") + "/" +
		escapePath(c.bucket) + "/" + escapePath(key)
	objectURL.RawPath = ""
	request, err := http.NewRequestWithContext(ctx, method, objectURL.String(), body)
	if err != nil {
		return nil, fmt.Errorf("create RustFS request: %w", err)
	}

	now := c.now().UTC()
	date := now.Format("20060102")
	timestamp := now.Format("20060102T150405Z")
	request.Header.Set("x-amz-content-sha256", payloadHash)
	request.Header.Set("x-amz-date", timestamp)
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}

	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalHeaders := "host:" + request.URL.Host + "\n"
	if contentType != "" {
		signedHeaders = "content-type;" + signedHeaders
		canonicalHeaders += "content-type:" + contentType + "\n"
	}
	canonicalHeaders += "x-amz-content-sha256:" + payloadHash + "\n"
	canonicalHeaders += "x-amz-date:" + timestamp + "\n"

	canonicalRequest := strings.Join([]string{
		method,
		canonicalURI(request.URL),
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")
	scope := date + "/" + region + "/s3/aws4_request"
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		timestamp,
		scope,
		hashHex([]byte(canonicalRequest)),
	}, "\n")
	signature := c.signature(date, stringToSign)
	request.Header.Set(
		"Authorization",
		"AWS4-HMAC-SHA256 Credential="+c.access+"/"+scope+
			", SignedHeaders="+signedHeaders+", Signature="+signature,
	)
	return request, nil
}

func (c *Client) do(request *http.Request) error {
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("send RustFS request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return responseError("RustFS request", response)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	return nil
}

func responseError(operation string, response *http.Response) error {
	message, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	return fmt.Errorf("%s returned %s: %s", operation, response.Status, strings.TrimSpace(string(message)))
}

func (c *Client) signature(date, stringToSign string) string {
	dateKey := hmacSHA256([]byte("AWS4"+c.secret), date)
	regionKey := hmacSHA256(dateKey, region)
	serviceKey := hmacSHA256(regionKey, "s3")
	signingKey := hmacSHA256(serviceKey, "aws4_request")
	return hex.EncodeToString(hmacSHA256(signingKey, stringToSign))
}

func hmacSHA256(key []byte, value string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(value))
	return mac.Sum(nil)
}

func hashHex(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

func canonicalURI(value *url.URL) string {
	if value.RawPath != "" {
		return value.RawPath
	}
	return escapePath(value.Path)
}

func escapePath(value string) string {
	parts := strings.Split(value, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func validateKey(key string) error {
	if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, "\\") {
		return fmt.Errorf("RustFS object key is invalid")
	}
	for _, part := range strings.Split(key, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("RustFS object key is invalid")
		}
	}
	return nil
}

var emptySHA256 = hashHex(bytes.TrimSpace(nil))

func sortedQuery(values url.Values) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		for _, value := range values[key] {
			parts = append(parts, url.QueryEscape(key)+"="+url.QueryEscape(value))
		}
	}
	return strings.Join(parts, "&")
}
