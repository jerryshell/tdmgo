package miner

import (
	"bytes"
	"strings"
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

// TestTheLogSinkKeepsItsLevelThreshold guards the level the process log keeps.
// Warnings and errors are the default, so the fail2ban filter still sees the
// shape it matches; a higher level writes the whole stream, because an
// operator with no open interface has nothing else to read.
func TestTheLogSinkKeepsItsLevelThreshold(t *testing.T) {
	t.Parallel()

	var quiet bytes.Buffer
	quietBuffer := NewLogBuffer(10)
	quietBuffer.SetSink(&quiet, LevelWarn)

	quietBuffer.Call("a heartbeat")
	quietBuffer.Info("an informational line")
	quietBuffer.Warn("a warning")
	quietBuffer.Error("an error")

	for _, want := range []string{"a warning", "an error"} {
		if !strings.Contains(quiet.String(), want) {
			t.Errorf("the warning sink dropped %q:\n%s", want, quiet.String())
		}
	}

	for _, unwanted := range []string{"a heartbeat", "an informational line"} {
		if strings.Contains(quiet.String(), unwanted) {
			t.Errorf("the warning sink kept %q: %s", unwanted, quiet.String())
		}
	}

	var loud bytes.Buffer
	loudBuffer := NewLogBuffer(10)
	loudBuffer.SetSink(&loud, LevelCall)

	loudBuffer.Call("a heartbeat")
	loudBuffer.Info("an informational line")
	loudBuffer.Warn("a warning")
	loudBuffer.Error("an error")

	for _, want := range []string{"a heartbeat", "an informational line", "a warning", "an error"} {
		if !strings.Contains(loud.String(), want) {
			t.Errorf("the heartbeat sink dropped %q:\n%s", want, loud.String())
		}
	}

	// A level the sink does not know is the default: warnings and errors.
	var fallback bytes.Buffer
	fallbackBuffer := NewLogBuffer(10)
	fallbackBuffer.SetSink(&fallback, LogLevel("verbose"))

	fallbackBuffer.Info("dropped")
	fallbackBuffer.Warn("kept")

	if strings.Contains(fallback.String(), "dropped") {
		t.Errorf("an unknown level kept the information: %s", fallback.String())
	}

	if !strings.Contains(fallback.String(), "kept") {
		t.Errorf("an unknown level dropped the warning: %s", fallback.String())
	}
}

// TestParseLogLevelNamesTheFourLevelsAndFallsBackToWarnings guards the value a
// typo in the environment lands on: a level nobody can spell keeps the log
// quiet instead of filling the disk. It also holds the parser to the names the
// log lines carry, because the default of `TDMGO_LOG_LEVEL` is that name: a
// parser that took only `warn` would warn about the default it was handed at
// every boot.
func TestParseLogLevelNamesTheFourLevelsAndFallsBackToWarnings(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]LogLevel{
		"error":   LevelError,
		"ERROR":   LevelError,
		"warn":    LevelWarn,
		"warning": LevelWarn,
		"WARNING": LevelWarn,
		"info":    LevelInfo,
		"call":    LevelCall,
		"Call":    LevelCall,
	} {
		if got, ok := ParseLogLevel(name); !ok || got != want {
			t.Errorf("ParseLogLevel(%q) = %q, %v, want %q, true", name, got, ok, want)
		}
	}

	for _, name := range []string{"", "verbose", "loud"} {
		if got, ok := ParseLogLevel(name); ok || got != LevelWarn {
			t.Errorf("ParseLogLevel(%q) = %q, %v, want the warning fallback", name, got, ok)
		}
	}
}
