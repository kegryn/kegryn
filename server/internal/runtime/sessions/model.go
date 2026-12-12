package sessions

import "errors"

var ErrConflict = errors.New("session state or generation conflict")

type Session struct {
	ID                string
	OrganizationID    string
	CallID            string
	AgentVersionID    string
	RuntimeInstanceID string
	Generation        int64
	State             string
}
