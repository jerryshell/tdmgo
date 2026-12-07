package feature_test

import (
	"strconv"
	"testing"

	"go.laravel.com/webtest"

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

// TestTheDocumentNamesTheLanguageItRendered guards the html element: it said
// "en" whatever the interface showed, so a Chinese page was read aloud with an
// English voice and the browser picked its fallback font for the wrong script.
func TestTheDocumentNamesTheLanguageItRendered(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertSee(`<html lang="en">`)

	client.WithCookie("tdmgo_lang", "zh-CN").Get("/").AssertOK().AssertSee(`<html lang="zh-CN">`)
}

// TestTheLogsPageNamesTheAccountItRendered guards the stream: the page opened
// the system stream by number instead of the account it shows, so the lines
// collapsed to another account's and jumped back.
func TestTheLogsPageNamesTheAccountItRendered(t *testing.T) {
	client := tests.New(t)
	other := secondAccount(t, client, "second")

	client.Get("/logs?account=" + strconv.FormatInt(other.ID, 10)).
		AssertInertia("Logs").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("account", strconv.FormatInt(other.ID, 10)).Etc()
		})

	client.Get("/logs").
		AssertInertia("Logs").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("account", strconv.FormatInt(defaultAccountID(t, client), 10)).Etc()
		})
}
