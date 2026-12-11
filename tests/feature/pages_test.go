package feature_test

import (
	"strconv"
	"testing"

	"go.laravel.com/webtest"

	"app/handlers/api"
	"app/tests"
)

func TestTheDashboardPageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertInertia("Dashboard")
}

func TestThePagesRender(t *testing.T) {
	client := tests.New(t)

	for _, path := range []string{"/inventory", "/games", "/logs", "/settings", "/settings?view=accounts"} {
		client.Get(path).AssertOK()
	}
}

// TestTheDocumentNamesTheLanguageItRendered guards the html element: it said
// "en" whatever the interface showed, so a Chinese page was read aloud with an
// English voice and the browser picked its fallback font for the wrong script.
func TestTheDocumentNamesTheLanguageItRendered(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertSee(`lang="en"`)

	client.WithCookie("tdmgo_lang", "zh-CN").Get("/").AssertOK().AssertSee(`lang="zh-CN"`)
}

// TestTheDocumentNamesTheSchemeTheReaderPicked guards the first paint: the
// scheme lives in a cookie, and the server writes it on <html> before any
// script runs. Without it a reader who picked dark sees a light frame until the
// bundle loads, and a value the cookie cannot hold falls back to the device.
func TestTheDocumentNamesTheSchemeTheReaderPicked(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertSee(`data-color-scheme="system"`)
	client.WithCookie("tdmgo_scheme", "dark").Get("/").AssertOK().AssertSee(`data-color-scheme="dark"`)
	client.WithCookie("tdmgo_scheme", "light").Get("/").AssertOK().AssertSee(`data-color-scheme="light"`)
	client.WithCookie("tdmgo_scheme", "midnight").Get("/").AssertOK().AssertSee(`data-color-scheme="system"`)

	// The browser's own chrome follows the same choice, so the bar above a dark
	// page is dark. The tag with no media query is the one a picked scheme writes.
	client.WithCookie("tdmgo_scheme", "dark").Get("/").AssertOK().
		AssertSee(`<meta name="theme-color" content="#151210">`)
	client.WithCookie("tdmgo_scheme", "light").Get("/").AssertOK().
		AssertSee(`<meta name="theme-color" content="#fbfaf7">`)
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

// TestEveryPageKnowsWhereTheOthersAre guards the links: the interface wrote
// each page's path itself, so a renamed route left a link that led nowhere.
// The server names every route and sends the addresses with the page.
func TestEveryPageKnowsWhereTheOthersAre(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		for name, path := range map[string]string{
			"dashboard": "/",
			"inventory": "/inventory",
			"games":     "/games",
			"logs":      "/logs",
			"settings":  "/settings",
			"accounts":  "/accounts",
			"access":    "/access",
		} {
			props.Equals("links."+name, path).Etc()
		}
	})
}

// TestTheDocumentNamesTheApplication guards the tab: the root view carried no
// title, so a bookmark and a history entry read as the bare address.
func TestTheDocumentNamesTheApplication(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertSee(`<title data-inertia="title">TDM Go</title>`)
}

// TestEveryPageNamesTheBuildItCameFrom guards the footer's version: a number
// written into the interface would name the page's own build, not the binary
// that is running, and the two drift apart the moment a release is stamped.
func TestEveryPageNamesTheBuildItCameFrom(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("version", api.Version()).Etc()
	})
}
