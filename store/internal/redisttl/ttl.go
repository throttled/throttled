package redisttl

import (
	"math"
	"time"
)

// Seconds rounds ttl up to whole seconds, with a minimum of one second
// because Redis deletes keys with a zero or negative expiry.
func Seconds(ttl time.Duration) int64 {
	if ttl < time.Second {
		return 1
	}
	seconds := int64(ttl / time.Second)
	if ttl%time.Second != 0 {
		seconds++
	}
	return seconds
}

// Duration returns a whole-second TTL for clients that take a time.Duration.
// If the ceiling would overflow, use the largest representable whole second.
func Duration(ttl time.Duration) time.Duration {
	seconds := Seconds(ttl)
	const maxSeconds = int64(math.MaxInt64) / int64(time.Second)
	if seconds > maxSeconds {
		seconds = maxSeconds
	}
	return time.Duration(seconds) * time.Second
}
