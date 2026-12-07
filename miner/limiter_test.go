package miner

import (
	"testing"
	"time"
)

// TestLimiterSpacesOneCallPerInterval checks what the limiter promises Twitch:
// n calls take n slots of one interval each, so a burst cannot exceed the
// configured rate.
func TestLimiterSpacesOneCallPerInterval(t *testing.T) {
	t.Parallel()

	for _, perSecond := range []int{1, 5, 20} {
		limiter := NewLimiter(perSecond)

		if got, want := limiter.interval, time.Second/time.Duration(perSecond); got != want {
			t.Fatalf("NewLimiter(%d) interval = %s, want %s", perSecond, got, want)
		}
	}

	// A nonsensical rate falls back to the GraphQL default instead of a zero
	// interval, which would put no gap between calls at all.
	if limiter := NewLimiter(0); limiter.interval != NewLimiter(5).interval {
		t.Fatalf("NewLimiter(0) interval = %s, want the default", limiter.interval)
	}
}

// TestTheClientKeepsTwitchUnderItsTwoRates checks the two limits rule 7 names,
// on the client that makes the calls. The assertion is one-sided on purpose:
// the danger is a rate above the limit, which Twitch answers with a throttle.
func TestTheClientKeepsTwitchUnderItsTwoRates(t *testing.T) {
	t.Parallel()

	client := NewClient("token", ClientOptions{})

	if calls := time.Second / client.limiter.interval; calls > 5 {
		t.Fatalf("GraphQL allows %d calls per second, want at most 5", calls)
	}

	if calls := time.Second / client.mediaLimiter.interval; calls > 20 {
		t.Fatalf("playlist traffic allows %d calls per second, want at most 20", calls)
	}
}
