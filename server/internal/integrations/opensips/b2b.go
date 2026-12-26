package opensips

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// HangupInbound resolves B2B sessions by the stored agent-side SIP Call-ID.
// Only a definitive proxy-dialog miss falls through to the B2B lookup.
func (c *Client) HangupInbound(ctx context.Context, sipCallID string) error {
	proxyErr := c.Hangup(ctx, sipCallID)
	var rpcErr *RPCError
	if !errors.As(proxyErr, &rpcErr) || rpcErr.Code != 404 {
		return proxyErr
	}

	response, err := c.Command(ctx, Command{Name: "b2b_entities:list"})
	if err != nil {
		return err
	}
	payload, err := json.Marshal(response.Result)
	if err != nil {
		return fmt.Errorf("encode OpenSIPS B2B entities: %w", err)
	}
	var entities []struct {
		CallID string `json:"callid"`
		Key    string `json:"logic_key"`
	}
	if err := json.Unmarshal(payload, &entities); err != nil {
		return fmt.Errorf("decode OpenSIPS B2B entities: %w", err)
	}

	var key string
	for _, entity := range entities {
		if entity.CallID != strings.TrimSpace(sipCallID) || entity.Key == "" {
			continue
		}
		if key != "" && key != entity.Key {
			return fmt.Errorf("SIP Call-ID belongs to multiple OpenSIPS B2B sessions")
		}
		key = entity.Key
	}
	if key == "" {
		return proxyErr
	}
	_, err = c.Command(ctx, Command{
		Name:   "b2b_logic:terminate_call",
		Params: map[string]string{"key": key},
	})
	return err
}
