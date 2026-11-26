package nats

import (
	"errors"
	"fmt"
	"strings"
)

const SubjectPrefix = "kegryn"

var ErrInvalidSubject = errors.New("nats: invalid subject")

// BuildSubject constructs a Kegryn-scoped subject from literal tokens.
// Wildcards are deliberately excluded so publishers cannot broaden a subject.
func BuildSubject(tokens ...string) (string, error) {
	if len(tokens) == 0 {
		return "", fmt.Errorf("%w: at least one token is required", ErrInvalidSubject)
	}

	parts := make([]string, 0, len(tokens)+1)
	parts = append(parts, SubjectPrefix)
	for _, token := range tokens {
		if token == "" || strings.TrimSpace(token) != token || strings.ContainsAny(token, ".*> \t\r\n") {
			return "", fmt.Errorf("%w: invalid token %q", ErrInvalidSubject, token)
		}
		parts = append(parts, token)
	}
	return strings.Join(parts, "."), nil
}

// ValidateSubject validates a concrete NATS subject without wildcards.
func ValidateSubject(subject string) error {
	if subject == "" || strings.TrimSpace(subject) != subject {
		return ErrInvalidSubject
	}
	tokens := strings.Split(subject, ".")
	if tokens[0] != SubjectPrefix {
		return fmt.Errorf("%w: subject must start with %q", ErrInvalidSubject, SubjectPrefix)
	}
	for _, token := range tokens {
		if token == "" || strings.ContainsAny(token, "*> \t\r\n") {
			return fmt.Errorf("%w: %q", ErrInvalidSubject, subject)
		}
	}
	return nil
}
