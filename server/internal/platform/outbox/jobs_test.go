package outbox

import (
	"testing"
	"time"
)

func TestRetryDelayUsesExponentialBackoffAndCap(t *testing.T) {
	base := time.Second
	maximum := 10 * time.Second
	tests := []struct {
		attempt int32
		want    time.Duration
	}{
		{attempt: 1, want: time.Second},
		{attempt: 2, want: 2 * time.Second},
		{attempt: 3, want: 4 * time.Second},
		{attempt: 4, want: 8 * time.Second},
		{attempt: 5, want: 10 * time.Second},
		{attempt: 20, want: 10 * time.Second},
	}
	for _, test := range tests {
		if got := retryDelay(test.attempt, base, maximum); got != test.want {
			t.Errorf("retryDelay(%d) = %s, want %s", test.attempt, got, test.want)
		}
	}
}

func TestDecodeHeadersRejectsNewlineInjection(t *testing.T) {
	_, err := decodeHeaders([]byte(`{"X-Test":["safe\r\nInjected: value"]}`))
	if err == nil {
		t.Fatal("expected invalid header value to be rejected")
	}
}
