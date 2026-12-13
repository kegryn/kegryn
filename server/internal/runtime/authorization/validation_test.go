package authorization

import (
	"crypto/sha256"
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

func TestRequestValidation(t *testing.T) {
	digest := sha256.Sum256([]byte("{}"))
	valid := Request{
		InstanceID:      uuid.New(),
		OrganizationID:  uuid.New(),
		SessionID:       uuid.New(),
		CallID:          uuid.New(),
		AgentID:         uuid.New(),
		Generation:      1,
		ToolName:        "call_status",
		Operation:       "read",
		TaskID:          "task",
		ArgumentsDigest: digest[:],
	}
	if err := valid.validate(); err != nil {
		t.Fatal(err)
	}

	cases := map[string]func(*Request){
		"missing organization":   func(r *Request) { r.OrganizationID = uuid.Nil },
		"missing instance":       func(r *Request) { r.InstanceID = uuid.Nil },
		"other arguments":        func(r *Request) { r.ArgumentsDigest = make([]byte, 32) },
		"missing session":        func(r *Request) { r.SessionID = uuid.Nil },
		"missing generation":     func(r *Request) { r.Generation = 0 },
		"overflowing generation": func(r *Request) { r.Generation = 1 << 63 },
		"unknown tool":           func(r *Request) { r.ToolName = "other" },
		"wrong operation":        func(r *Request) { r.Operation = "write" },
		"blank task":             func(r *Request) { r.TaskID = " " },
		"missing digest":         func(r *Request) { r.ArgumentsDigest = nil },
	}
	for name, modify := range cases {
		t.Run(name, func(t *testing.T) {
			request := valid
			modify(&request)
			if err := request.validate(); err != ErrDenied {
				t.Fatalf("expected denial, got %v", err)
			}
		})
	}
}
