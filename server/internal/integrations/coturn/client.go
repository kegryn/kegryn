package coturn

import "time"

// Client generates TURN REST API credentials for a Coturn server configured
// with use-auth-secret. It does not make network requests to Coturn.
type Client struct {
	sharedSecret []byte
	now           func() time.Time
}

// NewClient creates a credential client using the Coturn shared secret.
// The secret is copied so callers may safely reuse or clear their input buffer.
func NewClient(sharedSecret []byte) (*Client, error) {
	if len(sharedSecret) == 0 {
		return nil, ErrMissingSharedSecret
	}

	secret := append([]byte(nil), sharedSecret...)
	return &Client{
		sharedSecret: secret,
		now:          time.Now,
	}, nil
}
