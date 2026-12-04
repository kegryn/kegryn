package rustfs

import (
    "context"
    "crypto/hmac"
    "crypto/sha256"
    "encoding/hex"
    "fmt"
    "io"
    "net/http"
    "net/url"
    "strings"
)

import (
    "context"
    "crypto/hmac"
    "crypto/sha256"
    "encoding/hex"
    "fmt"
    "io"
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
	objectPath := c.bucket
	if key != "" {
		objectPath += "/" + key
	}
	objectURL.Path = strings.TrimRight(objectURL.Path, "/") + "/" + objectPath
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


var emptySHA256 = hashHex(nil)
