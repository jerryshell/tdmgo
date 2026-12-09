package miner

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestEachAccountStartsAtItsOwnOffset checks the offset that keeps N accounts
// apart. Every account with an ID gets its own place inside the interval, and
// the same account asks for the same place every time, so a restart is not a
// new pattern of requests.
func TestEachAccountStartsAtItsOwnOffset(t *testing.T) {
	t.Parallel()

	const interval = 60 * time.Second

	taken := map[time.Duration]int64{}

	for id := int64(1); id <= 5; id++ {
		offset := RefreshStagger(id, interval)

		if offset < 0 || offset >= interval {
			t.Fatalf("account %d offset = %s, want inside [0, %s)", id, offset, interval)
		}

		if other, ok := taken[offset]; ok {
			t.Fatalf("accounts %d and %d share the offset %s", other, id, offset)
		}

		taken[offset] = id

		if again := RefreshStagger(id, interval); again != offset {
			t.Fatalf("account %d offset changed: %s then %s", id, offset, again)
		}
	}

	// The first account, and an interval that cannot be divided, both have to
	// answer something rather than divide by zero.
	if got := RefreshStagger(0, interval); got != 0 {
		t.Fatalf("account 0 offset = %s, want 0", got)
	}

	if got := RefreshStagger(3, 0); got != 0 {
		t.Fatalf("offset with no interval = %s, want 0", got)
	}
}

// TestTheFirstRefreshWaitsForTheStagger checks that a started engine spends its
// offset doing nothing. The line a refresh writes is the observable: it appears
// only after the offset has passed.
func TestTheFirstRefreshWaitsForTheStagger(t *testing.T) {
	t.Parallel()

	const stagger = 150 * time.Millisecond

	var calls atomic.Int32

	logs := NewLogBuffer(50)
	engine := NewEngine(EngineOptions{Client: testClient(t, &calls), Log: logs, Stagger: stagger})

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	go engine.Run(ctx)

	// A tenth of the offset is long gone, and the engine must still be quiet.
	time.Sleep(stagger / 3)

	if lines := logs.Entries(0, 0); len(lines) != 0 {
		t.Fatalf("the engine already refreshed %s after starting, before its %s offset: %q", stagger/3, stagger, lines[0].Message)
	}

	deadline := time.Now().Add(5 * time.Second)
	for calls.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("no request reached Twitch within %s of the %s offset", 5*time.Second, stagger)
		}

		time.Sleep(5 * time.Millisecond)
	}

	// The line comes before the request, so a refresh that reached Twitch must
	// have written it first.
	if !fetched(logs) {
		t.Fatal("a request reached Twitch before the refresh wrote its line")
	}
}

// fetched reports whether the log holds a refresh's first line.
func fetched(logs *LogBuffer) bool {
	for _, line := range logs.Entries(0, 0) {
		if strings.Contains(line.Message, "fetching inventory") {
			return true
		}
	}

	return false
}
