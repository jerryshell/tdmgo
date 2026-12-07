package feature_test

import (
	"testing"

	"app/tests"
)

func TestTheDashboardPageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertInertia("Dashboard")
}

func TestThePagesRender(t *testing.T) {
	client := tests.New(t)

	for _, path := range []string{"/inventory", "/games", "/logs", "/settings", "/accounts"} {
		client.Get(path).AssertOK()
	}
}
