package coturn

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// GenerateCredential creates a Coturn TURN REST API credential.
//
// Coturn expects the username format "<unix-expiry>:<user-id>" and a
// base64-encoded HMAC-SHA1 password calculated over that complete username
// using the configured shared secret.
func (c *Client) GenerateCredential(request CredentialRequest) (Credential, error) {
	if c == nil || len(c.sharedSecret) == 0 {
		return Credential{}, ErrMissingSharedSecret
	}
	if err := validateUserID(request.UserID); err != nil {
		return Credential{}, err
	}
	if request.TTL <= 0 {
		return Credential{}, ErrInvalidTTL
	}

	now := c.now().UTC()
	expiry := now.Add(request.TTL)
	expiryUnix := expiry.Unix()
	// Coturn interprets the username timestamp at whole-second precision.
	// Round up so the credential never expires earlier than the requested TTL.
	if expiry.Nanosecond() > 0 {
		expiryUnix++
	}
	expiresAt := time.Unix(expiryUnix, 0).UTC()
	if !expiresAt.After(now) {
		return Credential{}, fmt.Errorf("%w: expiration is not in the future", ErrInvalidTTL)
	}

	username := fmt.Sprintf("%d:%s", expiryUnix, request.UserID)
	mac := hmac.New(sha1.New, c.sharedSecret)
	_, _ = mac.Write([]byte(username))

	return Credential{
		Username:  username,
		Password:  base64.StdEncoding.EncodeToString(mac.Sum(nil)),
		ExpiresAt: expiresAt,
	}, nil
}

func validateUserID(userID string) error {
	if userID == "" || strings.TrimSpace(userID) != userID || strings.Contains(userID, ":") {
		return ErrInvalidUserID
	}
	for _, r := range userID {
		if unicode.IsControl(r) {
			return ErrInvalidUserID
		}
	}
	return nil
}
