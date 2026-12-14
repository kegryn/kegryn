package subscriptions

import "testing"

func TestProration(t *testing.T) {
	for raw, want := range map[string]int64{"1": 170_000_000, "0.50": 85_000_000, "0.333333333": 56_666_666} {
		got, err := proratedCredits(raw)
		if err != nil || got != want {
			t.Fatalf("%s got %d %v", raw, got, err)
		}
	}
	for _, raw := range []string{"", "0", "-1", "1.1", "1e4", "1/2"} {
		if _, err := proratedCredits(raw); err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}
