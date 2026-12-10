package valkey

import (
	"context"
	"errors"
	"fmt"
	"strconv"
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

const telecomMetricsCountersKey = "kegryn:metrics:telecom:counters"
const telecomMetricsGaugesKey = "kegryn:metrics:telecom:gauges"

// FixedWindowDecision describes the result of consuming one fixed-window quota slot.
type FixedWindowDecision struct {
	Allowed   bool
	Limit     int64
	Remaining int64
	ResetAt   time.Time
}

// ConsumeFixedWindow increments a quota counter and sets its expiry on the first request in the window.
func (c *Client) ConsumeFixedWindow(ctx context.Context, key string, limit int64, window time.Duration) (FixedWindowDecision, error) {
	if err := c.validateCacheRequest(ctx, key); err != nil {
		return FixedWindowDecision{}, err
	}
	if limit <= 0 || window <= 0 {
		return FixedWindowDecision{}, fmt.Errorf("%w: positive rate limit and window are required", ErrInvalidConfig)
	}
	count, err := c.client.Do(ctx, c.client.B().Incr().Key(key).Build()).AsInt64()
	if err != nil {
		return FixedWindowDecision{}, fmt.Errorf("valkey: increment rate limit key %q: %w", key, err)
	}
	if count == 1 {
		milliseconds := window / time.Millisecond
		if window%time.Millisecond != 0 {
			milliseconds++
		}
		if milliseconds < 1 {
			milliseconds = 1
		}
		if err := c.client.Do(ctx, c.client.B().Pexpire().Key(key).Milliseconds(int64(milliseconds)).Build()).Error(); err != nil {
			_ = c.client.Do(ctx, c.client.B().Del().Key(key).Build()).Error()
			return FixedWindowDecision{}, fmt.Errorf("valkey: expire rate limit key %q: %w", key, err)
		}
	}
	ttl, err := c.client.Do(ctx, c.client.B().Pttl().Key(key).Build()).AsInt64()
	if err != nil {
		return FixedWindowDecision{}, fmt.Errorf("valkey: read rate limit TTL for %q: %w", key, err)
	}
	if ttl < 0 {
		return FixedWindowDecision{}, fmt.Errorf("valkey: rate limit key %q has no expiry", key)
	}
	remaining := limit - count
	if remaining < 0 {
		remaining = 0
	}
	return FixedWindowDecision{Allowed: count <= limit, Limit: limit, Remaining: remaining, ResetAt: time.Now().Add(time.Duration(ttl) * time.Millisecond)}, nil
}

func (c *Client) AllowFixedWindow(ctx context.Context, key string, limit int64, window time.Duration) (bool, error) {
	decision, err := c.ConsumeFixedWindow(ctx, key, limit, window)
	return decision.Allowed, err
}

// IncrementMetric increments a bounded-cardinality telecom counter.
func (c *Client) IncrementMetric(ctx context.Context, field string, maxSeries int64) error {
	if err := c.validateCacheRequest(ctx, field); err != nil {
		return err
	}
	exists, err := c.client.Do(ctx, c.client.B().Hexists().Key(telecomMetricsCountersKey).Field(field).Build()).AsBool()
	if err != nil {
		return fmt.Errorf("valkey: check telecom metric series: %w", err)
	}
	if !exists && maxSeries > 0 {
		count, err := c.client.Do(ctx, c.client.B().Hlen().Key(telecomMetricsCountersKey).Build()).AsInt64()
		if err != nil {
			return fmt.Errorf("valkey: count telecom metric series: %w", err)
		}
		if count >= maxSeries {
			return nil
		}
	}
	if err := c.client.Do(ctx, c.client.B().Hincrby().Key(telecomMetricsCountersKey).Field(field).Increment(1).Build()).Error(); err != nil {
		return fmt.Errorf("valkey: increment telecom metric: %w", err)
	}
	return nil
}

// SetMetricGauge stores a telecom gauge value.
func (c *Client) SetMetricGauge(ctx context.Context, field string, value float64, maxSeries int64) error {
	if err := c.validateCacheRequest(ctx, field); err != nil {
		return err
	}
	exists, err := c.client.Do(ctx, c.client.B().Hexists().Key(telecomMetricsGaugesKey).Field(field).Build()).AsBool()
	if err != nil {
		return fmt.Errorf("valkey: check telecom gauge series: %w", err)
	}
	if !exists && maxSeries > 0 {
		count, err := c.client.Do(ctx, c.client.B().Hlen().Key(telecomMetricsGaugesKey).Build()).AsInt64()
		if err != nil {
			return fmt.Errorf("valkey: count telecom gauge series: %w", err)
		}
		if count >= maxSeries {
			return nil
		}
	}
	encoded := strconv.FormatFloat(value, 'g', -1, 64)
	if err := c.client.Do(ctx, c.client.B().Hset().Key(telecomMetricsGaugesKey).FieldValue().FieldValue(field, encoded).Build()).Error(); err != nil {
		return fmt.Errorf("valkey: set telecom gauge: %w", err)
	}
	return nil
}

// TelecomMetrics returns the current telecom counters and gauges.
func (c *Client) TelecomMetrics(ctx context.Context) (map[string]string, map[string]string, error) {
	if err := c.validateCacheRequest(ctx, telecomMetricsCountersKey); err != nil {
		return nil, nil, err
	}
	counters, err := c.client.Do(ctx, c.client.B().Hgetall().Key(telecomMetricsCountersKey).Build()).AsStrMap()
	if err != nil {
		return nil, nil, fmt.Errorf("valkey: read telecom counters: %w", err)
	}
	gauges, err := c.client.Do(ctx, c.client.B().Hgetall().Key(telecomMetricsGaugesKey).Build()).AsStrMap()
	if err != nil {
		return nil, nil, fmt.Errorf("valkey: read telecom gauges: %w", err)
	}
	return counters, gauges, nil
}
