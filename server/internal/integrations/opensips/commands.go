package opensips

import "context"

const CommandPing = "ps"

func (c *Client) Ping(ctx context.Context) (Response, error) {
	return c.Command(ctx, Command{Name: CommandPing})
}
