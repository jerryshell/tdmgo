// Package gate renders the way in: the page where a token is pasted, and the
// two calls that set and clear the cookie it leaves behind.
package gate

import (
	"net/http"
	"strings"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/access"
	"app/miner"
)

// loginPath is the page a caller lands on without a token.
const loginPath = "/access"

// LanguageCookie carries a language chosen on the sign-in page. It exists
// because that page has no identity yet, so it cannot save a setting.
const LanguageCookie = "tdmgo_lang"

// ColorSchemeCookie carries the reader's choice of light, dark or system. Like
// the language, it is a preference of the reader and not a setting of the
// miner, so it needs no token and is read before the page is drawn.
const ColorSchemeCookie = "tdmgo_scheme"

// Show renders the login page.
//
// A link may carry the token, which turns a share into one click. The address
// keeps it: a reload, or a language switch, must leave the field filled.
func Show(r *web.Request) *web.Response {
	query, _ := r.Query[pageQuery]()

	props := inertia.Props{
		"next":  query.Next,
		"setup": !access.Any(r),
	}

	if query.Token != "" {
		props["token"] = query.Token
	}

	// A caller without a token cannot save a setting, so the page remembers the
	// choice in a cookie of its own, and every later visit reads it here.
	if cookie, err := r.Cookie(LanguageCookie); err == nil && miner.KnownLanguage(cookie.Value) {
		props["language"] = cookie.Value
	}

	return inertia.Render("Access", props)
}

// Store checks a pasted token and, when it is valid, remembers it in a cookie
// named after its digest. The token text never reaches browser storage: the
// cookie is HttpOnly, so a script on the page cannot read it.
func Store(r *web.Request) *web.Response {
	form, err := r.Validate[tokenInput]()
	if err != nil {
		return web.Fail(err)
	}

	token, ok := access.Identify(r, access.Hash(form.Token))
	if !ok {
		// The same lines and the same limit as the guard, so a brute force
		// against this page is as visible to fail2ban as one against the API.
		if access.NoteRejectedLogin(r) {
			return web.JSON(map[string]any{"ok": false, "message": "blocked"}).
				WithStatus(http.StatusTooManyRequests)
		}

		return web.JSON(map[string]any{"ok": false, "message": "rejected"}).WithStatus(http.StatusUnauthorized)
	}

	access.ForgiveLogin(r)

	next := safeNext(form.Next)

	return web.JSON(map[string]any{"ok": true, "next": next, "role": token.Role}).
		WithCookie(access.SessionCookie(r, token.Hash))
}

// safeNext keeps the page after sign-in on this site. A path starting with two
// slashes is another host to the browser, so "//example.com" would hand the
// visitor to whoever wrote the link.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") {
		return "/"
	}

	for _, r := range next {
		if r < 0x20 || r == 0x7f {
			return "/"
		}
	}

	return next
}

// Destroy forgets the cookie. The token itself stays valid until an admin
// revokes it, and the page moves to the sign-in form once this answers.
func Destroy(r *web.Request) *web.Response {
	return web.JSON(map[string]any{"ok": true}).WithoutCookie(access.CookieName)
}

// pageQuery is what a link may carry: where to go after signing in, and the
// token itself.
type pageQuery struct {
	Next  string `json:"next" form:"next"`
	Token string `json:"token" form:"token"`
}

// tokenInput is the login form.
type tokenInput struct {
	Token string `json:"token" form:"token" validate:"required"`
	Next  string `json:"next" form:"next"`
}
