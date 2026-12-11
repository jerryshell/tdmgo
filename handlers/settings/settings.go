package settings

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/api"
)

// The two views the settings page renders, chosen by ?view=.
const (
	// ViewSettings is what the miner does: the ranking, the switches and the
	// machine's own settings.
	ViewSettings = "settings"
	// ViewAccounts is who it mines for: the signed-in account, the switch, and
	// the list of accounts.
	ViewAccounts = "accounts"
)

// AccountsAddress is the settings page opened on its account view. The pages
// that cannot open without an account send a visitor here, and the old
// /accounts path redirects here, so the address is written once.
const AccountsAddress = "/settings?view=" + ViewAccounts

// Show renders the settings page, on the view the address asks for.
func Show(r *web.Request) *web.Response {
	// A fresh install has nothing the settings view can save, and the account
	// view is the one that adds an account, so it is what a visitor without one
	// gets. Any other value falls back to the settings view.
	view := ViewSettings
	if r.URL.Query().Get("view") == ViewAccounts || api.NoAccounts(r) {
		view = ViewAccounts
	}

	status := api.CurrentStatus(r)

	return inertia.Render("Settings", inertia.Props{
		"settings": status.Settings,
		"login":    status.Login,
		"signIn":   api.CurrentSignIn(r),
		"state":    status.State,
		"view":     view,
	})
}
