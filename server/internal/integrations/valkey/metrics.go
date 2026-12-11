package valkey

import (
	"context"
	"fmt"
	"strconv"

	valkeygo "github.com/valkey-io/valkey-go"
)

const (
	telecomCountersKey = "kegryn:metrics:telecom:counters"
	telecomGaugesKey   = "kegryn:metrics:telecom:gauges"
)

var updateMetric = valkeygo.NewLuaScript(`
if redis.call('HEXISTS', KEYS[1], ARGV[1]) == 0
    and redis.call('HLEN', KEYS[1]) >= tonumber(ARGV[2]) then
  return 0
end
if ARGV[3] == 'increment' then
  return redis.call('HINCRBY', KEYS[1], ARGV[1], 1)
end
return redis.call('HSET', KEYS[1], ARGV[1], ARGV[3])
`)

func (c *Client) IncrementMetric(ctx context.Context, field string, maxSeries int64) error {
	return c.writeMetric(ctx, telecomCountersKey, field, "increment", maxSeries)
}

func (c *Client) SetMetricGauge(ctx context.Context, field string, value float64, maxSeries int64) error {
	return c.writeMetric(ctx, telecomGaugesKey, field, strconv.FormatFloat(value, 'g', -1, 64), maxSeries)
}

func (c *Client) writeMetric(ctx context.Context, key, field, value string, maxSeries int64) error {
	if err := c.validateCacheRequest(ctx, field); err != nil {
		return err
	}
	if err := updateMetric.Exec(ctx, c.client, []string{key}, []string{
		field, strconv.FormatInt(maxSeries, 10), value,
	}).Error(); err != nil {
		return fmt.Errorf("valkey: update telecom metric: %w", err)
	}
	return nil
}

func (c *Client) TelecomMetrics(ctx context.Context) (map[string]string, map[string]string, error) {
	if err := c.validateCacheRequest(ctx, telecomCountersKey); err != nil {
		return nil, nil, err
	}
	counters, err := c.client.Do(ctx, c.client.B().Hgetall().Key(telecomCountersKey).Build()).AsStrMap()
	if err != nil {
		return nil, nil, fmt.Errorf("valkey: read telecom counters: %w", err)
	}
	gauges, err := c.client.Do(ctx, c.client.B().Hgetall().Key(telecomGaugesKey).Build()).AsStrMap()
	if err != nil {
		return nil, nil, fmt.Errorf("valkey: read telecom gauges: %w", err)
	}
	return counters, gauges, nil
}
