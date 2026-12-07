package miner

import (
	"testing"
	"time"
)

func TestLogBufferWatchStopReleasesTheWatcher(t *testing.T) {
	t.Parallel()

	buffer := NewLogBuffer(10)

	_, stop := buffer.Watch()
	if got := buffer.Watchers(); got != 1 {
		t.Fatalf("watchers = %d, want 1", got)
	}

	stop()

	if got := buffer.Watchers(); got != 0 {
		t.Fatalf("watchers after stop = %d, want 0", got)
	}

	// A second stop must stay safe: the stream and the request context both call it.
	stop()

	if got := buffer.Watchers(); got != 0 {
		t.Fatalf("watchers after double stop = %d, want 0", got)
	}
}

func TestLogBufferAddNeverBlocksOnASlowWatcher(t *testing.T) {
	t.Parallel()

	buffer := NewLogBuffer(10)
	channel, stop := buffer.Watch()
	defer stop()

	// Do not read the channel: its 64-slot buffer fills, then updates are
	// dropped for this watcher instead of stalling the engine.
	done := make(chan struct{})

	go func() {
		defer close(done)
		for index := 0; index < 500; index++ {
			buffer.Info("line %d", index)
		}
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Add blocked on a watcher that does not read")
	}

	if got := len(channel); got != cap(channel) {
		t.Fatalf("buffered entries = %d, want the channel full at %d", got, cap(channel))
	}

	if got := len(buffer.Entries(0, 0)); got != 10 {
		t.Fatalf("retained entries = %d, want the buffer capacity 10", got)
	}
}
