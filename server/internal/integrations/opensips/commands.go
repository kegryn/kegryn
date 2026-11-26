package opensips

import (
	"context"
	"fmt"
	"strings"
)

// Call executes an OpenSIPS MI command using JSON-RPC 2.0.
// params may be a positional array, a named object, or nil, depending on the command.
// If result is non-nil, the command result is decoded into it.
func (c *Client) Call(ctx context.Context, method string, params any, result any) error {
	if c == nil || c.httpClient == nil {
		return ErrClientUnavailable
	}
	if ctx == nil {
		return fmt.Errorf("%w: context is required", ErrInvalidRequest)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if method == "" || strings.TrimSpace(method) != method {
		return fmt.Errorf("%w: method is required and must not contain surrounding whitespace", ErrInvalidRequest)
	}

	requestID := c.requestID.Add(1)
	payload, err := marshalRequest(method, params, requestID)
	if err != nil {
		return fmt.Errorf("%w: encode request: %w", ErrInvalidRequest, err)
	}

	requestCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	body, err := c.post(requestCtx, payload)
	if err != nil {
		return fmt.Errorf("opensips: execute MI command %q: %w", method, err)
	}

	response, err := decodeResponse(body, requestID)
	if err != nil {
		return err
	}
	if response.Error != nil {
		return response.Error
	}
	if result != nil {
		if err := unmarshalResult(response.Result, result); err != nil {
			return fmt.Errorf("%w: decode result for %q: %w", ErrInvalidResponse, method, err)
		}
	}
	return nil
}
