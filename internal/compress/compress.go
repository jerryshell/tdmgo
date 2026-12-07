// Package compress gzips buffered responses when the client asks for it. The
// campaign list is several hundred kilobytes, and the pages poll it, so the
// saving matters on a phone connection.
package compress

import (
	"bytes"
	"compress/gzip"
	"strings"

	"go.laravel.com/web"
)

// minBytes keeps small responses (and their headers) untouched.
const minBytes = 1024

// Middleware compresses buffered text and JSON responses.
type Middleware struct{}

// Handle wraps the response when the request accepts gzip.
func (Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res == nil || len(res.Body) < minBytes {
		return res
	}

	// Streams (server-sent events, downloads) have no buffered body.
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		return res
	}

	if res.Header.Get("Content-Encoding") != "" {
		return res
	}

	contentType := res.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "application/json") && !strings.HasPrefix(contentType, "text/") {
		return res
	}

	var buffer bytes.Buffer

	writer := gzip.NewWriter(&buffer)
	if _, err := writer.Write(res.Body); err != nil {
		return res
	}

	if err := writer.Close(); err != nil {
		return res
	}

	res.Body = buffer.Bytes()
	res.Header.Set("Content-Encoding", "gzip")
	res.Header.Set("Vary", "Accept-Encoding")
	res.Header.Del("Content-Length")

	return res
}
