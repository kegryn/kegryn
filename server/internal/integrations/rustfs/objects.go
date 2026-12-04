package rustfs

import (
    "context"
    "crypto/sha256"
    "encoding/hex"
    "fmt"
    "io"
    "net/http"
    "strings"
)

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

