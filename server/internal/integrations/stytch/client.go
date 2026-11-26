// Package stytch provides Kegryn's Stytch Consumer authentication integration.
package stytch

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/stytchauth/stytch-go/v16/stytch/consumer/stytchapi"
)

var ErrInvalidConfig = errors.New("stytch: invalid client configuration")

// Config contains the credentials for a Stytch Consumer project.
type Config struct {
	ProjectID string
	Secret    string
}

// Client provides access to Stytch Consumer authentication and user operations.
type Client struct {
	api *stytchapi.API
}

// NewClient creates a Stytch Consumer API client.
func NewClient(config Config) (*Client, error) {
	projectID := strings.TrimSpace(config.ProjectID)
	secret := strings.TrimSpace(config.Secret)
	if projectID == "" || secret == "" {
		return nil, ErrInvalidConfig
	}

	api, err := stytchapi.NewClient(
		projectID,
		secret,
		stytchapi.WithHTTPClient(&http.Client{Timeout: 10 * time.Second}),
	)
	if err != nil {
		return nil, err
	}

	return &Client{api: api}, nil
}
