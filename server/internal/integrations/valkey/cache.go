package valkey

import (
	"context"
	"errors"
	"fmt"
	"time"

	valkeygo "github.com/valkey-io/valkey-go"
)

var ErrCacheMiss = errors.New("valkey: cache key not found")

// Get retrieves a string value from Valkey.
func (c *Client) Get(ctx context.Context, key string) (string, error) {
	if err := c.validateCacheRequest(ctx, key); err != nil {
		return "", err
	}

	value, err := c.client.Do(ctx, c.client.B().Get().Key(key).Build()).ToString()
	if valkeygo.IsValkeyNil(err) {
		return "", ErrCacheMiss
	}
	if err != nil {
		return "", fmt.Errorf("valkey: get key %q: %w", key, err)
	}
	return value, nil
}

// Set stores a string value. A non-positive TTL stores the value without an
// expiration; a positive TTL is rounded up to Valkey's millisecond precision.
func (c *Client) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	if err := c.validateCacheRequest(ctx, key); err != nil {
		return err
	}
	if ttl < 0 {
		return fmt.Errorf("%w: cache TTL cannot be negative", ErrInvalidConfig)
	}

	command := c.client.B().Set().Key(key).Value(value).Build()
	if ttl > 0 {
		milliseconds := ttl / time.Millisecond
		if ttl%time.Millisecond != 0 {
			milliseconds++
		}
		command = c.client.B().Set().Key(key).Value(value).PxMilliseconds(int64(milliseconds)).Build()
	}
	if err := c.client.Do(ctx, command).Error(); err != nil {
		return fmt.Errorf("valkey: set key %q: %w", key, err)
	}
	return nil
}

// Delete removes a key from Valkey.
func (c *Client) Delete(ctx context.Context, key string) error {
	if err := c.validateCacheRequest(ctx, key); err != nil {
		return err
	}
	if err := c.client.Do(ctx, c.client.B().Del().Key(key).Build()).Error(); err != nil {
		return fmt.Errorf("valkey: delete key %q: %w", key, err)
	}
	return nil
}

// Exists reports whether a key exists in Valkey.
func (c *Client) Exists(ctx context.Context, key string) (bool, error) {
	if err := c.validateCacheRequest(ctx, key); err != nil {
		return false, err
	}

	count, err := c.client.Do(ctx, c.client.B().Exists().Key(key).Build()).AsInt64()
	if err != nil {
		return false, fmt.Errorf("valkey: check key %q: %w", key, err)
	}
	return count > 0, nil
}

func (c *Client) validateCacheRequest(ctx context.Context, key string) error {
	if c == nil || c.client == nil {
		return ErrClientClosed
	}
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidConfig)
	}
	if key == "" {
		return fmt.Errorf("%w: cache key is required", ErrInvalidConfig)
	}
	return nil
}
