package opensips

import "context"

const CommandGetStatistics = "get_statistics"

func (c *Client) GetStatistics(ctx context.Context) (Response, error) {
	return c.Command(ctx, Command{
		Name:   CommandGetStatistics,
		Params: map[string]any{"statistics": []string{"dialog:", "tm:"}},
	})
}
