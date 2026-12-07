// Package httplog logs failed HTTP responses into the system log stream, so
// a bug report can name the endpoint and the status without a browser session.
package httplog

import (
	"app/internal/logsafe"

	"go.laravel.com/web"

	"app/services"
)

// Middleware logs every non-2xx response. Successes stay silent, because the
// pages poll heavily.
type Middleware struct{}

// Handle wraps the request and reports failures to the system stream.
func (Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res == nil || res.Status < 400 {
		return res
	}

	if log := services.From(r).Miner.SystemLog(); log != nil {
		log.Warn("http %s %s -> %d", logsafe.Line(r.Method), logsafe.Line(r.URL.Path), res.Status)
	}

	return res
}
