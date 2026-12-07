package settings

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/api"
)

// Show renders the settings form.
func Show(r *web.Request) *web.Response {
	if api.NoAccounts(r) {
		return web.Redirect("/accounts")
	}

	status := api.CurrentStatus(r)

	return inertia.Render("Settings", inertia.Props{
		"settings": status.Settings,
		"login":    status.Login,
		"signIn":   api.CurrentSignIn(r),
		"state":    status.State,
	})
}
