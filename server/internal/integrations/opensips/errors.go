package opensips

import "fmt"

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("OpenSIPS MI error %d: %s", e.Code, e.Message)
}
