package authentication

import (
	"errors"

	"github.com/kegryn/kegryn/server/internal/identity/challenges"
)

var ErrDenied = errors.New("authentication rejected")
var ErrLimited = errors.New("authentication rate exceeded")

type Command struct {
	Action                                   string
	Version                                  int64
	Email, Password, Code, Name, RedirectURI string
}

type Result struct {
	State    string  `json:"state"`
	Version  int64   `json:"version"`
	Email    *string `json:"email,omitempty"`
	Exchange string  `json:"exchange,omitempty"`
	Recovery bool    `json:"recovery,omitempty"`
	Session  string  `json:"-"`
	delivery string
}

type Service struct {
	Keys     challenges.Keys
	Redirect string
}
