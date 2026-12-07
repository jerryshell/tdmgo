// Package csrf refuses a write that another site started in a browser.
//
// The access cookie is HttpOnly and SameSite=Lax, so a browser does not attach
// it to a cross-site POST. This check is the second lock: it reads the headers
// a browser sets on its own, so a page on another origin cannot write even
// where SameSite is not honored.
package csrf

import (
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/web"
)

// Middleware refuses a cookie-authenticated write from another origin.
type Middleware struct{}

// Handle lets safe methods through, and lets a request through when it carries
// a bearer token: that is a script, not a page, and another origin cannot set
// the header without reading the token first.
func (Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return next(r)
	}

	if strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
		return next(r)
	}

	// A browser states the site it speaks for. Neither header means an older
	// browser or a command-line client, which cannot be cross-site in the way
	// this check guards against.
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		if site != "same-origin" {
			return refuse(r)
		}

		return next(r)
	}

	origin := r.Header.Get("Origin")
	if origin == "" || sameOrigin(origin, config.From(r).App.URL) {
		return next(r)
	}

	return refuse(r)
}

// sameOrigin reports whether origin names the application's own scheme, host
// and port.
func sameOrigin(origin, appURL string) bool {
	from, err := url.Parse(origin)
	if err != nil {
		return false
	}

	app, err := url.Parse(appURL)
	if err != nil {
		return false
	}

	return strings.EqualFold(from.Scheme, app.Scheme) && strings.EqualFold(from.Host, app.Host)
}

// refuse answers the status the framework uses for a refusal it can name.
func refuse(r *web.Request) *web.Response {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		return web.Abortf(http.StatusForbidden, "%s", "cross-site request refused")
	}

	return web.Abortf(http.StatusForbidden, "%s", http.StatusText(http.StatusForbidden))
}
