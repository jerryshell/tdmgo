package feature_test

import (
	"net/http"
	"testing"

	"app/tests"
)

// TestAFloodOfAPICallsIsThrottled guards the JSON API: the open tab polls it,
// so a loop in one page or a script left running could spend the process's time
// on itself. One client gets a fixed allowance a minute.
//
// The check asks only that the refusal arrives, never on which call: the limit
// refills as it counts, so a slow machine spends a few calls more than the
// allowance before the bucket runs dry.
func TestAFloodOfAPICallsIsThrottled(t *testing.T) {
	client := tests.New(t)

	for range 400 {
		if client.Get("/api/status").Status == http.StatusTooManyRequests {
			return
		}
	}

	t.Fatal("400 calls in a minute were all answered, so nothing throttles the API")
}
