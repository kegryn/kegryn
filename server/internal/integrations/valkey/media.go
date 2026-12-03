package valkey

import (
	"context"
	"fmt"
	"time"
)

func (c *Client) ScanKeys(ctx context.Context, pattern string) ([]string, error) {
	if err := c.validate(); err != nil {
		return nil, err
	}
	if ctx == nil || pattern == "" {
		return nil, fmt.Errorf("Valkey scan context and pattern are required")
	}

	var (
		cursor uint64
		keys   []string
	)
	for {
		batch, next, err := c.compat.Scan(ctx, cursor, pattern, 100).Result()
		if err != nil {
			return nil, fmt.Errorf("scan Valkey keys: %w", err)
		}
		keys = append(keys, batch...)
		cursor = next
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
	if ctx == nil || nodeID == "" || sessionID == "" || capacity <= 0 || ttl <= 0 {
		return false, "", fmt.Errorf("valid media lease context, ids, capacity, and TTL are required")
	}

	const script = `
if Valkey.call('EXISTS', KEYS[1]) == 0 then
  return 'missing'
end
if Valkey.call('EXISTS', KEYS[2]) == 1 then
  return 'draining'
end

local owner = Valkey.call('GET', KEYS[4])
if owner then
  if owner ~= ARGV[1] then
    return 'owned'
  end
  Valkey.call('ZADD', KEYS[3], ARGV[3], ARGV[2])
  Valkey.call('PEXPIRE', KEYS[3], ARGV[4])
  Valkey.call('PEXPIRE', KEYS[4], ARGV[4])
  return 'ok'
end

Valkey.call('ZREMRANGEBYSCORE', KEYS[3], '-inf', ARGV[5])
if Valkey.call('ZCARD', KEYS[3]) >= tonumber(ARGV[6]) then
  return 'capacity'
end

Valkey.call('ZADD', KEYS[3], ARGV[3], ARGV[2])
Valkey.call('PEXPIRE', KEYS[3], ARGV[4])
Valkey.call('SET', KEYS[4], ARGV[1], 'PX', ARGV[4])
return 'ok'
`

	now := time.Now()
	expiry := now.Add(ttl)
	reason, err := c.compat.Eval(
		ctx,
		script,
		[]string{nodeKey, drainingKey, leasesKey, ownerKey},
		nodeID,
		sessionID,
		expiry.UnixMilli(),
		ttl.Milliseconds(),
		now.UnixMilli(),
		capacity,
	).Text()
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
	if ctx == nil || nodeID == "" || sessionID == "" || ttl <= 0 {
		return fmt.Errorf("valid media lease refresh context, ids, and TTL are required")
	}

	const script = `
if Valkey.call('EXISTS', KEYS[1]) == 0 then
  return 0
end
local owner = Valkey.call('GET', KEYS[3])
if not owner or owner ~= ARGV[1] then
  return 0
end
Valkey.call('ZADD', KEYS[2], ARGV[3], ARGV[2])
Valkey.call('PEXPIRE', KEYS[2], ARGV[4])
Valkey.call('PEXPIRE', KEYS[3], ARGV[4])
return 1
`
	ok, err := c.compat.Eval(
		ctx,
		script,
		[]string{nodeKey, leasesKey, ownerKey},
		nodeID,
		sessionID,
		time.Now().Add(ttl).UnixMilli(),
		ttl.Milliseconds(),
	).Bool()
	if err != nil {
		return fmt.Errorf("refresh Valkey media lease: %w", err)
	}
	if !ok {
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
	if ctx == nil || nodeID == "" || sessionID == "" {
		return fmt.Errorf("valid media lease release context and ids are required")
	}

	const script = `
Valkey.call('ZREM', KEYS[1], ARGV[2])
local owner = Valkey.call('GET', KEYS[2])
if owner and owner == ARGV[1] then
  Valkey.call('DEL', KEYS[2])
end
return 1
`
	if err := c.compat.Eval(
		ctx,
		script,
		[]string{leasesKey, ownerKey},
		nodeID,
		sessionID,
	).Err(); err != nil {
		return fmt.Errorf("release Valkey media lease: %w", err)
	}
	return nil
}

func (c *Client) CountMediaLeases(
	ctx context.Context,
	leasesKey string,
) (int64, error) {
	if ctx == nil || leasesKey == "" {
		return 0, fmt.Errorf("media lease count context and key are required")
	}
	now := time.Now().UnixMilli()
	if err := c.compat.ZRemRangeByScore(ctx, leasesKey, "-inf", fmt.Sprintf("%d", now)).Err(); err != nil {
		return 0, fmt.Errorf("prune Valkey media leases: %w", err)
	}
	count, err := c.compat.ZCard(ctx, leasesKey).Result()
	if err != nil {
		return 0, fmt.Errorf("count Valkey media leases: %w", err)
	}
	return count, nil
}
