package valkey

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

func (c *Client) ScanKeys(ctx context.Context, pattern string) ([]string, error) {
	if err := c.validateCacheRequest(ctx, pattern); err != nil {
		return nil, err
	}

	var (
		cursor uint64
		keys   []string
	)
	for {
		command := c.client.B().Scan().Cursor(cursor).Match(pattern).Count(100).Build()
		batch, err := c.client.Do(ctx, command).AsScanEntry()
		if err != nil {
			return nil, fmt.Errorf("scan Valkey keys: %w", err)
		}
		keys = append(keys, batch.Elements...)
		cursor = batch.Cursor
		if cursor == 0 {
			break
		}
	}
	return keys, nil
}

func (c *Client) AcquireMediaLease(
	ctx context.Context,
	nodeKey string,
	drainingKey string,
	leasesKey string,
	ownerKey string,
	nodeID string,
	sessionID string,
	capacity int64,
	ttl time.Duration,
) (bool, string, error) {
	if err := c.validateCacheRequest(ctx, nodeKey); err != nil {
		return false, "", err
	}
	if nodeID == "" || sessionID == "" || capacity <= 0 || ttl <= 0 {
		return false, "", fmt.Errorf("valid media lease ids, capacity, and TTL are required")
	}

	const script = `
if redis.call('EXISTS', KEYS[1]) == 0 then
  return 'missing'
end
if redis.call('EXISTS', KEYS[2]) == 1 then
  return 'draining'
end

local owner = redis.call('GET', KEYS[4])
if owner then
  if owner ~= ARGV[1] then
    return 'owned'
  end
  redis.call('ZADD', KEYS[3], ARGV[3], ARGV[2])
  redis.call('PEXPIRE', KEYS[3], ARGV[4])
  redis.call('PEXPIRE', KEYS[4], ARGV[4])
  return 'ok'
end

redis.call('ZREMRANGEBYSCORE', KEYS[3], '-inf', ARGV[5])
if redis.call('ZCARD', KEYS[3]) >= tonumber(ARGV[6]) then
  return 'capacity'
end

redis.call('ZADD', KEYS[3], ARGV[3], ARGV[2])
redis.call('PEXPIRE', KEYS[3], ARGV[4])
redis.call('SET', KEYS[4], ARGV[1], 'PX', ARGV[4])
return 'ok'
`

	now := time.Now()
	expiry := now.Add(ttl)
	command := c.client.B().Eval().Script(script).Numkeys(4).
		Key(nodeKey, drainingKey, leasesKey, ownerKey).
		Arg(nodeID, sessionID, strconv.FormatInt(expiry.UnixMilli(), 10),
			strconv.FormatInt(ttl.Milliseconds(), 10), strconv.FormatInt(now.UnixMilli(), 10),
			strconv.FormatInt(capacity, 10)).Build()
	reason, err := c.client.Do(ctx, command).ToString()
	if err != nil {
		return false, "", fmt.Errorf("acquire Valkey media lease: %w", err)
	}
	return reason == "ok", reason, nil
}

func (c *Client) RefreshMediaLease(
	ctx context.Context,
	nodeKey string,
	leasesKey string,
	ownerKey string,
	nodeID string,
	sessionID string,
	ttl time.Duration,
) error {
	if err := c.validateCacheRequest(ctx, nodeKey); err != nil {
		return err
	}
	if nodeID == "" || sessionID == "" || ttl <= 0 {
		return fmt.Errorf("valid media lease refresh ids and TTL are required")
	}

	const script = `
if redis.call('EXISTS', KEYS[1]) == 0 then
  return 0
end
local owner = redis.call('GET', KEYS[3])
if not owner or owner ~= ARGV[1] then
  return 0
end
redis.call('ZADD', KEYS[2], ARGV[3], ARGV[2])
redis.call('PEXPIRE', KEYS[2], ARGV[4])
redis.call('PEXPIRE', KEYS[3], ARGV[4])
return 1
`
	command := c.client.B().Eval().Script(script).Numkeys(3).
		Key(nodeKey, leasesKey, ownerKey).
		Arg(nodeID, sessionID, strconv.FormatInt(time.Now().Add(ttl).UnixMilli(), 10),
			strconv.FormatInt(ttl.Milliseconds(), 10)).Build()
	refreshed, err := c.client.Do(ctx, command).AsInt64()
	if err != nil {
		return fmt.Errorf("refresh Valkey media lease: %w", err)
	}
	if refreshed != 1 {
		return fmt.Errorf("media session ownership is unavailable")
	}
	return nil
}

func (c *Client) ReleaseMediaLease(
	ctx context.Context,
	leasesKey string,
	ownerKey string,
	nodeID string,
	sessionID string,
) error {
	if err := c.validateCacheRequest(ctx, leasesKey); err != nil {
		return err
	}
	if nodeID == "" || sessionID == "" {
		return fmt.Errorf("valid media lease release ids are required")
	}

	const script = `
redis.call('ZREM', KEYS[1], ARGV[2])
local owner = redis.call('GET', KEYS[2])
if owner and owner == ARGV[1] then
  redis.call('DEL', KEYS[2])
end
return 1
`
	command := c.client.B().Eval().Script(script).Numkeys(2).
		Key(leasesKey, ownerKey).Arg(nodeID, sessionID).Build()
	if err := c.client.Do(ctx, command).Error(); err != nil {
		return fmt.Errorf("release Valkey media lease: %w", err)
	}
	return nil
}

func (c *Client) CountMediaLeases(
	ctx context.Context,
	leasesKey string,
) (int64, error) {
	if err := c.validateCacheRequest(ctx, leasesKey); err != nil {
		return 0, err
	}
	now := time.Now().UnixMilli()
	prune := c.client.B().
		Zremrangebyscore().
		Key(leasesKey).
		Min("-inf").
		Max(strconv.FormatInt(now, 10)).
		Build()
	if err := c.client.Do(ctx, prune).Error(); err != nil {
		return 0, fmt.Errorf("prune Valkey media leases: %w", err)
	}
	count, err := c.client.Do(ctx, c.client.B().Zcard().Key(leasesKey).Build()).AsInt64()
	if err != nil {
		return 0, fmt.Errorf("count Valkey media leases: %w", err)
	}
	return count, nil
}
