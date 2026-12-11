package encryption

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestScopedCredentialEnvelopes(t *testing.T) {
	cipher, err := New(base64.RawURLEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}

	const scope = "org/trunk/inbound"
	const secret = "fixture-secret"
	const legacy = "v1.AAAAAAAAAAAAAAAAqM44STgSDkN0K6ah34fIIzvA5yeAaxuYpKGzslwc"

	current, err := cipher.EncryptForScope(scope, secret)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(current, "v2.") {
		t.Fatal("new credentials must use the v2 envelope")
	}

	for version, encoded := range map[string]string{"v1": legacy, "v2": current} {
		t.Run(version, func(t *testing.T) {
			plaintext, err := cipher.DecryptForScope(scope, encoded)
			if err != nil || plaintext != secret {
				t.Fatalf("decrypt with original scope failed: %v", err)
			}
			if _, err := cipher.DecryptForScope("other-org/trunk/inbound", encoded); err == nil {
				t.Fatal("decrypt with a different scope succeeded")
			}
		})
	}
}
