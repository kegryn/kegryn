package opensips

import (
	"context"
	"encoding/json"
	"fmt"
)

const CommandGetStatistics = "get_statistics"

func (c *Client) GetStatistics(ctx context.Context) (Response, error) {
	return c.Command(ctx, Command{
		Name:   CommandGetStatistics,
		Params: json.RawMessage(fmt.Sprintf("{\"statistics\":[%s,%s]}", mustJSON("dialog:"), mustJSON("tm:"))),
	})
}
