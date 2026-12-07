// Package security sets the response headers a browser needs to trust the
// page and to keep its address out of other sites' logs.
package security

import (
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/web"
)

// Middleware adds the headers the framework does not:
//
//   - Referrer-Policy: no-referrer. A sign-in link carries the token in the
//     address, and the page loads a font from another origin. Without this
//     header the browser sends the full address there, token included.
//   - Strict-Transport-Security, when APP_URL is https. A browser that reached
//     the miner once over TLS must not fall back to plain HTTP.
type Middleware struct{}

// Handle sets the headers on the way out, keeping any a handler already chose.
func (Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)

	if res.Header.Get("Referrer-Policy") == "" {
		res.Header.Set("Referrer-Policy", "no-referrer")
	}

	if res.Header.Get("Strict-Transport-Security") == "" && strings.HasPrefix(config.From(r).App.URL, "https://") {
		res.Header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
	}

	// A sign-in link carries the token in the address. The page must not come
	// back from the back-forward cache with the field filled.
	if r.URL.Path == "/access" && res.Header.Get("Cache-Control") == "" {
		res.Header.Set("Cache-Control", "no-store")
	}

	return res
}
