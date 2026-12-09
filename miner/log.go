package miner

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// LogLevel ranks how important a log line is.
type LogLevel string

// Log levels, matching the upstream miner's names, most important first.
const (
	LevelError LogLevel = "ERROR"
	LevelWarn  LogLevel = "WARNING"
	LevelInfo  LogLevel = "INFO"
	LevelCall  LogLevel = "CALL"
)

// rankOf orders a level and reports whether it is one of the four. A sink
// keeps a line when the line ranks at least as high as the sink's level.
func rankOf(level LogLevel) (int, bool) {
	switch level {
	case LevelError:
		return 3, true
	case LevelWarn:
		return 2, true
	case LevelInfo:
		return 1, true
	case LevelCall:
		return 0, true
	}

	return 0, false
}

// ParseLogLevel reads a level as an operator writes it, and reports false for
// a name it does not know, so a caller can say a value went unread. The level
// it falls back to is the one the process log keeps: warnings and errors.
func ParseLogLevel(name string) (LogLevel, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "error":
		return LevelError, true
	case "warn", "warning":
		return LevelWarn, true
	case "info":
		return LevelInfo, true
	case "call":
		return LevelCall, true
	}

	return LevelWarn, false
}

// LogEntry is one line of engine output.
type LogEntry struct {
	ID      int64     `json:"id"`
	Time    time.Time `json:"time"`
	Level   LogLevel  `json:"level"`
	Message string    `json:"message"`
}

// LogBuffer keeps the most recent log lines in memory and hands them to
// subscribers such as a server-sent events handler.
type LogBuffer struct {
	mu          sync.Mutex
	entries     []LogEntry
	capacity    int
	nextID      int64
	watchers    map[int]chan LogEntry
	nextWatcher int

	// sink receives the lines the level keeps as plain ones, so an operator or
	// a fail2ban filter can read them without the interface. sinkFrom is the
	// rank of the least important line it keeps.
	sink     io.Writer
	sinkFrom int
}

// NewLogBuffer returns a buffer that keeps the last capacity entries.
func NewLogBuffer(capacity int) *LogBuffer {
	if capacity <= 0 {
		capacity = 500
	}

	return &LogBuffer{
		capacity: capacity,
		watchers: map[int]chan LogEntry{},
	}
}

// Add appends a line and notifies subscribers.
func (b *LogBuffer) Add(level LogLevel, format string, args ...any) {
	entry := LogEntry{
		Time:    time.Now(),
		Level:   level,
		Message: fmt.Sprintf(format, args...),
	}

	b.mu.Lock()
	b.nextID++
	entry.ID = b.nextID
	b.entries = append(b.entries, entry)
	if len(b.entries) > b.capacity {
		b.entries = b.entries[len(b.entries)-b.capacity:]
	}

	for _, watcher := range b.watchers {
		select {
		case watcher <- entry:
		default:
		}
	}

	sink, sinkFrom := b.sink, b.sinkFrom
	b.mu.Unlock()

	if sink == nil {
		return
	}

	// A level nobody ranks is written: it is more likely a new level than
	// noise, and dropping it would hide a fact.
	if rank, known := rankOf(entry.Level); known && rank < sinkFrom {
		return
	}

	fmt.Fprintf(sink, "%s %s %s\n", entry.Time.Format(time.RFC3339), entry.Level, entry.Message)
}

// SetSink sends every line at or above level to w as well, one plain line
// each. An unknown level means warnings and errors, which is what the process
// log keeps when nothing asks otherwise.
func (b *LogBuffer) SetSink(w io.Writer, level LogLevel) {
	from, known := rankOf(level)
	if !known {
		from, _ = rankOf(LevelWarn)
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.sink = w
	b.sinkFrom = from
}

// Info logs an informational line.
func (b *LogBuffer) Info(format string, args ...any) { b.Add(LevelInfo, format, args...) }

// Call logs a heartbeat or progress line.
func (b *LogBuffer) Call(format string, args ...any) { b.Add(LevelCall, format, args...) }

// Warn logs a warning.
func (b *LogBuffer) Warn(format string, args ...any) { b.Add(LevelWarn, format, args...) }

// Error logs an error.
func (b *LogBuffer) Error(format string, args ...any) { b.Add(LevelError, format, args...) }

// Entries returns up to limit of the newest entries, oldest first. An
// afterID greater than zero returns only entries newer than it.
func (b *LogBuffer) Entries(afterID int64, limit int) []LogEntry {
	b.mu.Lock()
	defer b.mu.Unlock()

	out := make([]LogEntry, 0, len(b.entries))
	for _, entry := range b.entries {
		if entry.ID > afterID {
			out = append(out, entry)
		}
	}

	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}

	return out
}

// Watchers reports how many subscribers watch the buffer. Tests use it to
// prove a stopped stream releases its watcher.
func (b *LogBuffer) Watchers() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return len(b.watchers)
}

// Watch returns a channel of new entries and a function that stops watching.
func (b *LogBuffer) Watch() (<-chan LogEntry, func()) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.nextWatcher++
	id := b.nextWatcher
	ch := make(chan LogEntry, 64)
	b.watchers[id] = ch

	stop := func() {
		b.mu.Lock()
		defer b.mu.Unlock()

		if watcher, ok := b.watchers[id]; ok {
			delete(b.watchers, id)
			close(watcher)
		}
	}

	return ch, stop
}
