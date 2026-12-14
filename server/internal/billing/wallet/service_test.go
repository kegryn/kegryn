package wallet

import (
	"math"
	"testing"
)

func TestCostMicros(t *testing.T) {
	for usage, want := range map[Usage]int64{{}: 0, {60, 0}: 30000, {600, 20}: 320000} {
		if got, err := usage.CostMicros(); err != nil || got != want {
			t.Fatalf("%v: got %d, %v", usage, got, err)
		}
	}
	for _, u := range []Usage{{-1, 0}, {0, -1}, {math.MaxInt64, 0}, {1, math.MaxInt64}, {math.MaxInt64 / 500, 1}} {
		if _, err := u.CostMicros(); err != ErrInvalidUsage {
			t.Fatalf("accepted %v", u)
		}
	}
}
