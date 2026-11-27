package coturn

import "errors"

var (
	// ErrMissingSharedSecret indicates that no TURN shared secret was provided.
	ErrMissingSharedSecret = errors.New("coturn: shared secret is required")
	// ErrInvalidUserID indicates that the credential user ID is empty or
	// contains characters that cannot safely be represented in the username.
	ErrInvalidUserID = errors.New("coturn: user ID is invalid")
	// ErrInvalidTTL indicates that the requested credential lifetime is not positive.
	ErrInvalidTTL = errors.New("coturn: credential TTL must be positive")
)
