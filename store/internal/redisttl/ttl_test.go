package redisttl

import (
	"math"
	"testing"
	"time"
)

func TestRounding(t *testing.T) {
	for _, tt := range []struct {
		name         string
		ttl          time.Duration
		wantSeconds  int64
		wantDuration time.Duration
	}{
		{"negative TTL", -time.Second, 1, time.Second},
		{"whole second", time.Second, 1, time.Second},
		{"fractional second", 1500 * time.Millisecond, 2, 2 * time.Second},
		{"nanosecond beyond float precision", (1<<24)*time.Second + time.Nanosecond, (1 << 24) + 1, ((1 << 24) + 1) * time.Second},
		{"ceiling above 32-bit int", math.MaxInt32*time.Second + time.Millisecond, math.MaxInt32 + 1, (math.MaxInt32 + 1) * time.Second},
		{"ceiling fits near duration max", math.MaxInt64 - time.Second, 9223372036, 9223372036 * time.Second},
		{"ceiling exceeds duration max", math.MaxInt64, 9223372037, 9223372036 * time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := Seconds(tt.ttl); got != tt.wantSeconds {
				t.Errorf("Seconds(%v) = %d, want %d", tt.ttl, got, tt.wantSeconds)
			}
			if got := Duration(tt.ttl); got != tt.wantDuration {
				t.Errorf("Duration(%v) = %v, want %v", tt.ttl, got, tt.wantDuration)
			}
		})
	}
}
