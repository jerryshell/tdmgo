package feature_test

import (
	"net/http"
	"testing"

	"app/tests"
)

// TestAFloodOfAPICallsIsThrottled guards the JSON API: the open tab polls it,
// so a loop in one page or a script left running could spend the process's time
// on itself. One client gets a fixed allowance a minute.
func TestAFloodOfAPICallsIsThrottled(t *testing.T) {
	client := tests.New(t)

	// The allowance itself, then the first call over it.
	for range 120 {
		client.Get("/api/status").AssertOK()
	}

	client.Get("/api/status").AssertStatus(http.StatusTooManyRequests)
}
