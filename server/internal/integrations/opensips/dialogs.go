package opensips

import (
	"context"
	"fmt"
	"strings"
)

const (
	CommandListDialogs = "dlg_list"
	CommandTerminateDialog = "dlg_end_dlg"
)

func (c *Client) ListDialogs(ctx context.Context) (Response, error) {
	return c.Command(ctx, Command{Name: CommandListDialogs})
}

func (c *Client) TerminateDialog(ctx context.Context, dialogID string) (Response, error) {
	dialogID = strings.TrimSpace(dialogID)
	if dialogID == "" {
		return Response{}, fmt.Errorf("OpenSIPS dialog ID is required")
	}
	return c.Command(ctx, Command{
		Name: CommandTerminateDialog,
		Params: map[string]any{"dlg_id": dialogID},
	})
}
