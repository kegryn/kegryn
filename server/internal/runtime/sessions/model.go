package sessions

import "errors"

var ErrConflict = errors.New("session state or generation conflict")

type Session struct {
	Instructions       string
	ModelConfiguration []byte
	AllowCallStatus    bool
	ID                 string
	OrganizationID     string
	CallID             string
	AgentID            string
	RuntimeInstanceID  string
	Generation         int64
	State              string
}
