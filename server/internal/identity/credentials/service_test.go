package credentials

import (
	"strings"
	"testing"
)

func TestPasswordProfiles(t *testing.T) {
	for _, p := range []string{"short", "            ", strings.Repeat("a", 257)} {
		if _, err := Hash(p); err == nil {
			t.Fatal("accepted invalid password length")
		}
	}
	const secret = "correct sample passphrase"
	a, err := Hash(secret)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Hash(secret)
	if err != nil || a == b || !verify(a, secret) || verify(a, secret+"!") || verify(strings.Replace(a, "65536", "999999999", 1), secret) {
		t.Fatal("password verification or salt failure")
	}
}
