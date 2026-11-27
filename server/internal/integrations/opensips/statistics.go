package opensips

import (
	"context"
	"fmt"
	"strings"
)

// GetStatistics returns OpenSIPS statistics matching the requested prefixes.
// With no prefixes, all available statistics are requested.
func (c *Client) GetStatistics(ctx context.Context, prefixes ...string) (map[string]any, error) {
	var params any
	if len(prefixes) > 0 {
		for _, prefix := range prefixes {
			if strings.TrimSpace(prefix) == "" || strings.TrimSpace(prefix) != prefix {
				return nil, fmt.Errorf("%w: statistic prefixes must be non-empty and trimmed", ErrInvalidRequest)
			}
		}
		params = [][]string{prefixes}
	}

	var statistics map[string]any
	if err := c.Call(ctx, "get_statistics", params, &statistics); err != nil {
		return nil, err
	}
	return statistics, nil
}
