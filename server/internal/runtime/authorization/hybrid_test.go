package authorization

import (
	"encoding/base64"
	"testing"

	"github.com/google/uuid"
)

func TestBothSignaturesAndBodyRequired(t *testing.T) {
	k, err := NewKeys()
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	token, err := k.Sign(t.Context(), Claims{InvocationID: id})
	if err != nil {
		t.Fatal(err)
	}
	if c, err := k.Verify(t.Context(), token); err != nil || c.InvocationID != id {
		t.Fatal("roundtrip", err)
	}
	original, _ := base64.RawURLEncoding.DecodeString(token)
	for _, i := range []int{0, 64, len(original) - 1} {
		altered := append([]byte(nil), original...)
		altered[i] ^= 1
		if _, err := k.Verify(t.Context(), base64.RawURLEncoding.EncodeToString(altered)); err == nil {
			t.Fatal("accepted tampering", i)
		}
	}
}
