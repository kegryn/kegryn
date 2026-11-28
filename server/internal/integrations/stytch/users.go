package stytch

import (
    "context"
    "errors"
    "fmt"
    "strings"

    "github.com/stytchauth/stytch-go/v16/stytch/consumer/users"
)

var ErrVerifiedEmailNotFound = errors.New("stytch: verified email not found")

// GetVerifiedEmail returns a verified email address for a Stytch Consumer user.
func (c *Client) GetVerifiedEmail(ctx context.Context, userID string) (string, error) {
    if c == nil || c.api == nil || c.api.Users == nil {
        return "", ErrUnavailable
    }

    userID = strings.TrimSpace(userID)
    if userID == "" {
        return "", ErrVerifiedEmailNotFound
    }
    if err := ctx.Err(); err != nil {
        return "", err
    }

    result, err := c.api.Users.Get(ctx, &users.GetParams{
        UserID: userID,
    })
    if err != nil {
        return "", fmt.Errorf("%w: get user: %v", ErrUnavailable, err)
    }

    for _, email := range result.Emails {
        address := strings.TrimSpace(email.Email)
        if email.Verified && address != "" {
            return address, nil
        }
    }

    return "", ErrVerifiedEmailNotFound
}
