package opensips

import (
	"encoding/json"
	"errors"
	"fmt"
)

var (
	ErrInvalidConfig = errors.New("opensips: invalid client configuration")
	ErrInvalidRequest = errors.New("opensips: invalid management request")
	ErrInvalidResponse = errors.New("opensips: invalid management response")
	ErrClientClosed = errors.New("opensips: client is unavailable")
)

// RPCError is an error returned by an OpenSIPS JSON-RPC command.
type RPCError struct {
	Code int `json:"code"`
	Message string `json:"message"`
	Data json.RawMessage `json:"data,omitempty"`
}

// Error implements error.
func (e *RPCError) Error() string {
	if e == nil {
		return "opensips: JSON-RPC error"
	}
	return fmt.Sprintf("opensips: JSON-RPC error %d: %s", e.Code, e.Message)
}

// HTTPError reports a non-success HTTP response from the MI endpoint.
type HTTPError struct {
	StatusCode int
	Body string
}

// Error implements error.
func (e *HTTPError) Error() string {
	if e == nil {
		return "opensips: HTTP error"
	}
	if e.Body == "" {
		return fmt.Sprintf("opensips: MI endpoint returned HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("opensips: MI endpoint returned HTTP %d: %s", e.StatusCode, e.Body)
}
