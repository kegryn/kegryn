package credentials

import (
	"strings"
	"testing"
)

func TestPasswordValidation(t *testing.T) {
	for _, password := range []string{"", "short         ", strings.Repeat("é", 11), strings.Repeat("a", 257)} {
		if validatePassword(password) == nil {
			t.Fatal("invalid password accepted")
		}
	}
	password := strings.Repeat("é", 12)
	hash, err := Hash(password)
	if err != nil || !verify(hash, password) {
		t.Fatal("valid password rejected")
	}
	for _, invalid := range []string{"", current + "bad", strings.Replace(hash, "m=65536", "m=999999999", 1)} {
		if verify(invalid, password) {
			t.Fatal("invalid credential accepted")
		}
	}
}
