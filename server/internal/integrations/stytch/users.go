package stytch

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/stytchauth/stytch-go/v16/stytch/consumer/users"
)

var ErrNoVerifiedEmail = errors.New("stytch: user has no verified email")

// Profile contains the Stytch user data Kegryn needs.
type Profile struct {
	Email string
}

// GetUserProfile retrieves a user's verified email from Stytch.
func (c *Client) GetUserProfile(ctx context.Context, userID string) (Profile, error) {
	if c == nil || c.api == nil || c.api.Users == nil {
		return Profile{}, ErrUnavailable
	}

	userID = strings.TrimSpace(userID)
	if userID == "" {
		return Profile{}, ErrUnavailable
	}

	response, err := c.api.Users.Get(ctx, &users.GetParams{UserID: userID})
	if err != nil {
		return Profile{}, fmt.Errorf("%w: get user profile: %v", ErrUnavailable, err)
	}
	if response == nil {
		return Profile{}, ErrUnavailable
	}

	for _, email := range response.Emails {
		address := strings.TrimSpace(email.Email)
		if email.Verified && address != "" {
			return Profile{Email: address}, nil
		}
	}

	return Profile{}, ErrNoVerifiedEmail
}
