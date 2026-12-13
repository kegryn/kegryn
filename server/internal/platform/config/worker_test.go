package config

import (
	"strings"
	"testing"
)

func TestWorkerRequiresReloop(t *testing.T) {
	cfg := Config{
		DatabaseURL:   "db",
		ValkeyAddress: "cache",
		NATSURL:       "events",
		EncryptionKey: "key",
		ReloopKey:     "test-key",
		ReloopFrom:    "Kegryn <noreply@kegryn.com>",
	}
	if err := cfg.ValidateForWorker(); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"", "  "} {
		missing := cfg
		missing.ReloopKey = value
		if err := missing.ValidateForWorker(); err == nil || !strings.Contains(err.Error(), "RELOOP_KEY") {
			t.Fatalf("expected RELOOP_KEY error, got %v", err)
		}
		missing = cfg
		missing.ReloopFrom = value
		if err := missing.ValidateForWorker(); err == nil || !strings.Contains(err.Error(), "RELOOP_FROM") {
			t.Fatalf("expected RELOOP_FROM error, got %v", err)
		}
	}
}
