package stytch

import (
	"context"
	"errors"
	"fmt"
	"strings"

	consumerusers "github.com/stytchauth/stytch-go/v16/stytch/consumer/users"
)

var ErrIncompleteUserProfile = errors.New("stytch: user profile has no email address")

// UserProfile contains the Stytch profile fields Kegryn persists.
type UserProfile struct {
	UserID        string
	Email         string
	EmailVerified bool
	FullName      *string
	AvatarURL     *string
}

// GetUserProfile retrieves the authoritative Consumer user profile from Stytch.
func (c *Client) GetUserProfile(ctx context.Context, userID string) (UserProfile, error) {
	if c == nil || c.api == nil || c.api.Users == nil {
		return UserProfile{}, ErrUnavailable
	}
	if ctx == nil || strings.TrimSpace(userID) == "" {
		return UserProfile{}, ErrIncompleteUserProfile
	}

	response, err := c.api.Users.Get(ctx, &consumerusers.GetParams{
		UserID: strings.TrimSpace(userID),
	})
	if err != nil {
		return UserProfile{}, fmt.Errorf("stytch: get user profile: %w", err)
	}
	if response == nil {
		return UserProfile{}, ErrIncompleteUserProfile
	}

	profile := UserProfile{UserID: response.UserID}
	for _, email := range response.Emails {
		if strings.TrimSpace(email.Email) == "" {
			continue
		}
		if profile.Email == "" || email.Verified {
			profile.Email = strings.TrimSpace(email.Email)
			profile.EmailVerified = email.Verified
		}
		if email.Verified {
			break
		}
	}
	if profile.Email == "" {
		return UserProfile{}, ErrIncompleteUserProfile
	}

	if response.Name != nil {
		name := strings.TrimSpace(strings.Join([]string{
			response.Name.FirstName,
			response.Name.MiddleName,
			response.Name.LastName,
		}, " "))
		if name != "" {
			profile.FullName = &name
		}
	}

	for _, provider := range response.Providers {
		if avatarURL := strings.TrimSpace(provider.ProfilePictureURL); avatarURL != "" {
			profile.AvatarURL = &avatarURL
			break
		}
	}

	return profile, nil
}
