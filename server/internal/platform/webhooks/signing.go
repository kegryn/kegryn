package webhooks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"
)

// SignPayload returns a versioned HMAC-SHA256 signature over timestamp and body.
// The timestamp is included in the signed input to make replay windows enforceable.
func SignPayload(secret, payload []byte, timestamp time.Time) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(strconv.FormatInt(timestamp.Unix(), 10)))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(payload)
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}

// VerifyPayload compares signatures in constant time.
func VerifyPayload(secret, payload []byte, timestamp time.Time, signature string) bool {
	expected := SignPayload(secret, payload, timestamp)
	return hmac.Equal([]byte(expected), []byte(signature))
}
