package valkey

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/ulule/limiter/v3"
	"github.com/ulule/limiter/v3/drivers/store/common"
	valkeygo "github.com/valkey-io/valkey-go"
)

const rateLimitPrefix = "kegryn:ratelimit:"

var fixedWindow = valkeygo.NewLuaScript(`
local increment = tonumber(ARGV[1])
local count = 0
if increment > 0 then
  count = redis.call('INCRBY', KEYS[1], increment)
else
  count = tonumber(redis.call('GET', KEYS[1])) or 0
end
local ttl = redis.call('PTTL', KEYS[1])
if increment > 0 and ttl < 0 then
  redis.call('PEXPIRE', KEYS[1], ARGV[2])
  ttl = tonumber(ARGV[2])
end
return {count, ttl}
`)

func (c *Client) AllowFixedWindow(
	ctx context.Context,
	key string,
	limit int64,
	period time.Duration,
) (bool, error) {
	result, err := c.rateLimit(ctx, rateLimitPrefix+"fixed:", key, 1, limiter.Rate{
		Limit:  limit,
		Period: period,
	})
	return err == nil && !result.Reached, err
}

type rateLimitStore struct {
	client *Client
}

func (c *Client) NewRateLimitStore() (limiter.Store, error) {
	if c == nil || c.client == nil {
		return nil, ErrClientClosed
	}
	return rateLimitStore{client: c}, nil
}

func (s rateLimitStore) Get(ctx context.Context, key string, rate limiter.Rate) (limiter.Context, error) {
	return s.Increment(ctx, key, 1, rate)
}

func (s rateLimitStore) Peek(ctx context.Context, key string, rate limiter.Rate) (limiter.Context, error) {
	return s.Increment(ctx, key, 0, rate)
}

func (s rateLimitStore) Reset(ctx context.Context, key string, rate limiter.Rate) (limiter.Context, error) {
	if err := s.client.validateCacheRequest(ctx, key); err != nil {
		return limiter.Context{}, err
	}
	if err := s.client.Delete(ctx, rateLimitPrefix+"http:"+key); err != nil {
		return limiter.Context{}, err
	}
	now := time.Now()
	return common.GetContextFromState(now, rate, now.Add(rate.Period), 0), nil
}

func (s rateLimitStore) Increment(
	ctx context.Context,
	key string,
	count int64,
	rate limiter.Rate,
) (limiter.Context, error) {
	return s.client.rateLimit(ctx, rateLimitPrefix+"http:", key, count, rate)
}

func (c *Client) rateLimit(
	ctx context.Context,
	prefix, key string,
	count int64,
	rate limiter.Rate,
) (limiter.Context, error) {
	if err := c.validateCacheRequest(ctx, key); err != nil {
		return limiter.Context{}, err
	}
	if count < 0 || rate.Limit <= 0 || rate.Period < time.Millisecond {
		return limiter.Context{}, fmt.Errorf("%w: invalid rate limit parameters", ErrInvalidConfig)
	}
	values, err := fixedWindow.Exec(ctx, c.client, []string{prefix + key}, []string{
		strconv.FormatInt(count, 10), strconv.FormatInt(rate.Period.Milliseconds(), 10),
	}).AsIntSlice()
	if err != nil {
		return limiter.Context{}, fmt.Errorf("valkey: rate limit: %w", err)
	}
	if len(values) != 2 {
		return limiter.Context{}, fmt.Errorf("valkey: unexpected rate limit response")
	}
	now := time.Now()
	expiration := now.Add(rate.Period)
	if values[1] >= 0 {
		expiration = now.Add(time.Duration(values[1]) * time.Millisecond)
	}
	return common.GetContextFromState(now, rate, expiration, values[0]), nil
}
