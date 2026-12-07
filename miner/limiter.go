package miner

import (
	"context"
	"sync"
	"time"
)

// Limiter spaces out calls to Twitch so several goroutines stay under a shared
// request rate.
type Limiter struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
}

// NewLimiter returns a limiter that allows at most one call per interval.
func NewLimiter(perSecond int) *Limiter {
	if perSecond <= 0 {
		perSecond = 5
	}

	return &Limiter{interval: time.Second / time.Duration(perSecond)}
}

// Wait blocks until the next slot is free, or returns the context error.
func (l *Limiter) Wait(ctx context.Context) error {
	l.mu.Lock()
	now := time.Now()
	slot := l.next
	if slot.Before(now) {
		slot = now
	}
	l.next = slot.Add(l.interval)
	l.mu.Unlock()

	delay := time.Until(slot)
	if delay <= 0 {
		return ctx.Err()
	}

	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
