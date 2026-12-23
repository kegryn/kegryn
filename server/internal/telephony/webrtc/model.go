package webrtc

import (
	"errors"
	"time"
)

type ICECredentials struct {
	ICEServers []ICEServer `json:"ice_servers" nullable:"false"`
	ExpiresAt  time.Time   `json:"expires_at"`
}

type ICEServer struct {
	URLs       []string `json:"urls"       nullable:"false"`
	Username   string   `json:"username"`
	Credential string   `json:"credential"`
}

var ErrIssueRateLimited = errors.New("TURN credential issuance rate limit exceeded")
