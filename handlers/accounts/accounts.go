// Package accounts renders the account management page.
package accounts

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

// Show renders the account list. The summaries come with the shared props, so
// the switcher and the page read the same data.
func Show(r *web.Request) *web.Response {
	return inertia.Render("Accounts", inertia.Props{})
}
