package s3

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

func (c *Client) newRequest(
	ctx context.Context,
	method string,
	key string,
	body io.Reader,
	payloadHash string,
	contentType string,
) (*http.Request, error) {
	objectURL := *c.endpoint
	if c.objectPrefix != "" {
		key = c.objectPrefix + "/" + key
	}
	if c.usePathStyle {
		key = c.bucket + "/" + key
	} else {
		host := c.bucket + "." + objectURL.Hostname()
		if port := objectURL.Port(); port != "" {
			host = net.JoinHostPort(host, port)
		}
		objectURL.Host = host
	}
	objectURL.Path = "/" + key
	objectURL.RawPath = escapePath(objectURL.Path)
	request, err := http.NewRequestWithContext(ctx, method, objectURL.String(), body)
	if err != nil {
		return nil, fmt.Errorf("create S3 request: %w", err)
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
	canonicalHeaders := ""
	if contentType != "" {
		signedHeaders = "content-type;" + signedHeaders
		canonicalHeaders += "content-type:" + contentType + "\n"
	}
	canonicalHeaders += "host:" + request.URL.Host + "\n"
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
	scope := date + "/" + c.region + "/s3/aws4_request"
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
		return fmt.Errorf("send S3 request: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return responseError("S3 request", response)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	return nil
}

func responseError(operation string, response *http.Response) error {
	return fmt.Errorf("%s returned HTTP %d", operation, response.StatusCode)
}

func (c *Client) signature(date, stringToSign string) string {
	dateKey := hmacSHA256([]byte("AWS4"+c.secret), date)
	regionKey := hmacSHA256(dateKey, c.region)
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
		parts[i] = strings.ReplaceAll(url.QueryEscape(parts[i]), "+", "%20")
	}
	return strings.Join(parts, "/")
}

func validateKey(key string) error {
	if key == "" || strings.HasPrefix(key, "/") || strings.Contains(key, "\\") {
		return fmt.Errorf("S3 object key is invalid")
	}
	for _, part := range strings.Split(key, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("S3 object key is invalid")
		}
	}
	return nil
}

var emptySHA256 = hashHex(nil)
