package valkey

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/ulule/limiter/v3"
)

const (
	incrementRateScript = `
local count = redis.call("INCRBY", KEYS[1], ARGV[1])
if count == tonumber(ARGV[1]) then
  redis.call("PEXPIRE", KEYS[1], ARGV[2])
end
local ttl = redis.call("PTTL", KEYS[1])
return {count, ttl}
`
	peekRateScript = `
local count = redis.call("GET", KEYS[1])
if not count then
  return {0, 0}
end
return {tonumber(count), redis.call("PTTL", KEYS[1])}
`
)

type rateLimitStore struct {
	client *Client
	prefix string
}

func (c *Client) NewRateLimitStore() (limiter.Store, error) {
	if err := c.validate(); err != nil {
		return nil, err
	}
	return &rateLimitStore{client: c, prefix: "kegryn:rate-limit"}, nil
}

func (s *rateLimitStore) Get(ctx context.Context, key string, rate limiter.Rate) (limiter.Context, error) {
	return s.Increment(ctx, key, 1, rate)
}

func (s *rateLimitStore) Increment(ctx context.Context, key string, count int64, rate limiter.Rate) (limiter.Context, error) {
	if err := s.validate(ctx, key, rate); err != nil {
		return limiter.Context{}, err
	}
	result, err := s.client.compat.Eval(ctx, incrementRateScript, []string{s.key(key)}, count, rate.Period.Milliseconds()).Slice()
	if err != nil {
		return limiter.Context{}, fmt.Errorf("increment Valkey rate limit: %w", err)
	}
	return s.contextFromResult(result, rate)
}

func (s *rateLimitStore) Peek(ctx context.Context, key string, rate limiter.Rate) (limiter.Context, error) {
	if err := s.validate(ctx, key, rate); err != nil {
		return limiter.Context{}, err
	}
	result, err := s.client.compat.Eval(ctx, peekRateScript, []string{s.key(key)}).Slice()
	if err != nil {
		return limiter.Context{}, fmt.Errorf("read Valkey rate limit: %w", err)
	}
	return s.contextFromResult(result, rate)
}

func (s *rateLimitStore) Reset(ctx context.Context, key string, rate limiter.Rate) (limiter.Context, error) {
	if err := s.validate(ctx, key, rate); err != nil {
		return limiter.Context{}, err
	}
	if err := s.client.compat.Del(ctx, s.key(key)).Err(); err != nil {
		return limiter.Context{}, fmt.Errorf("reset Valkey rate limit: %w", err)
	}
	return s.context(0, rate.Period, rate), nil
}

func (s *rateLimitStore) validate(ctx context.Context, key string, rate limiter.Rate) error {
	if err := s.client.validate(); err != nil {
		return err
	}
	if ctx == nil || key == "" || rate.Limit <= 0 || rate.Period <= 0 {
		return fmt.Errorf("Valkey rate limit context, key, and positive rate are required")
	}
	return nil
}

func (s *rateLimitStore) key(key string) string {
	return s.prefix + ":" + key
}

func (s *rateLimitStore) contextFromResult(result []interface{}, rate limiter.Rate) (limiter.Context, error) {
	if len(result) != 2 {
		return limiter.Context{}, fmt.Errorf("unexpected Valkey rate limit response")
	}
	count, err := strconv.ParseInt(fmt.Sprint(result[0]), 10, 64)
	if err != nil {
		return limiter.Context{}, fmt.Errorf("parse Valkey rate limit count: %w", err)
	}
	ttl, err := strconv.ParseInt(fmt.Sprint(result[1]), 10, 64)
	if err != nil {
		return limiter.Context{}, fmt.Errorf("parse Valkey rate limit TTL: %w", err)
	}
	expiration := rate.Period
	if ttl > 0 {
		expiration = time.Duration(ttl) * time.Millisecond
	}
	return s.context(count, expiration, rate), nil
}

func (s *rateLimitStore) context(count int64, expiration time.Duration, rate limiter.Rate) limiter.Context {
	if count < 0 {
		count = 0
	}
	remaining := rate.Limit - count
	if remaining < 0 {
		remaining = 0
	}
	return limiter.Context{
		Limit:     rate.Limit,
		Remaining: remaining,
		Reset:     time.Now().Add(expiration).Unix(),
		Reached:   count > rate.Limit,
	}
}
