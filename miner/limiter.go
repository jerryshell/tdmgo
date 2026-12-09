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

// scanWorkers is how many requests are in flight at once, in a scan and in the
// inventory's detail batches alike. A request takes about 1 to 2 seconds and the
// limiter allows five a second, so the limiter only becomes what paces the work
// at about five to ten requests in flight; eight keeps the pipe full without
// standing in the limiter's queue. Four was measured short: the pool, not the
// rate, was what a refresh waited for.
const scanWorkers = 8

// runScanJobs runs the jobs on at most scanWorkers goroutines and returns when
// every job has finished. A job writes its own slot and shares nothing else, so
// the order the answers arrive in cannot reach the result. When the context
// ends, the requests already sent report its error and the ones not yet
// dispatched are dropped.
func runScanJobs(ctx context.Context, jobs []func()) {
	if len(jobs) == 0 {
		return
	}

	workers := min(scanWorkers, len(jobs))
	queue := make(chan func())

	var running sync.WaitGroup
	running.Add(workers)

	for range workers {
		go func() {
			defer running.Done()

			for job := range queue {
				job()
			}
		}()
	}

dispatch:
	for _, job := range jobs {
		select {
		case queue <- job:
		case <-ctx.Done():
			break dispatch
		}
	}

	close(queue)
	running.Wait()
}
