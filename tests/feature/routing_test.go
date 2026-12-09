package feature_test

import (
	"net/http"
	"net/url"
	"testing"

	"app/tests"
)

// TestAnUnknownPathAnswersNotFoundForEveryMethod guards the fallback: since
// v0.3.0 it runs for GET and HEAD only, and an unknown path under the API
// prefix answers JSON instead, so a stray form post no longer reaches a page
// that never handled it.
func TestAnUnknownPathAnswersNotFoundForEveryMethod(t *testing.T) {
	client := tests.New(t)

	client.Get("/no-such-page").AssertStatus(http.StatusNotFound)
	client.Post("/no-such-page", url.Values{}).AssertStatus(http.StatusNotFound)
	client.Post("/api/no-such-endpoint", url.Values{}).AssertStatus(http.StatusNotFound)
}
