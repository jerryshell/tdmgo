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

	// The browser states the site it speaks for. A request from the page this
	// server answered has the server's own scheme and host, whatever the
	// operator put in APP_URL: a phone opens the LAN address, not the name in
	// the config.
	origin := r.Header.Get("Origin")
	if origin == "" {
		return next(r)
	}

	scheme := "http"
	if r.IsSecure() {
		scheme = "https"
	}

	if sameOrigin(origin, scheme+"://"+r.Host) {
		return next(r)
	}

	return refuse(r)
}

// sameOrigin reports whether origin names the same scheme, host and port as
// the address the server answered on.
func sameOrigin(origin, expected string) bool {
	from, err := url.Parse(origin)
	if err != nil {
		return false
	}

	app, err := url.Parse(expected)
	if err != nil {
		return false
	}

	return strings.EqualFold(from.Scheme, app.Scheme) && strings.EqualFold(from.Host, app.Host)
}

// refuse answers an API call with JSON, so the page can show the reason, and a
// page with the plain status.
func refuse(r *web.Request) *web.Response {
	reason := "the request came from another site, so it was refused; reload the page and try again"

	if strings.HasPrefix(r.URL.Path, "/api/") {
		return web.JSON(map[string]any{"message": reason}).WithStatus(http.StatusForbidden)
	}

	return web.Abortf(http.StatusForbidden, "%s", http.StatusText(http.StatusForbidden))
}
