package opensips

import (
	"fmt"
	"strings"
	"time"
)

type Command struct {
	Name   string
	Params any
}

func (c Command) Validate() error {
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("OpenSIPS MI method is required")
	}
	return nil
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
	ID      uint64 `json:"id"`
}

type Response struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id"`
	Result  any       `json:"result,omitempty"`
	Error   *RPCError `json:"error,omitempty"`
}

func (r Response) Validate() error {
	if r.JSONRPC != "2.0" {
		return fmt.Errorf("invalid OpenSIPS JSON-RPC version %q", r.JSONRPC)
	}
	if r.Error != nil {
		return fmt.Errorf("OpenSIPS MI error %d: %s", r.Error.Code, r.Error.Message)
	}
	return nil
}

type Event struct {
	Name      string
	Timestamp time.Time
	Params    map[string]string
}
