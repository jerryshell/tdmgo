package logs

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/api"
)

// Show renders the live log view with the newest lines already loaded.
func Show(r *web.Request) *web.Response {
	if api.NoAccounts(r) {
		return web.Redirect("/accounts")
	}

	return inertia.Render("Logs", inertia.Props{"entries": api.CurrentLogs(r, 0, 200)})
}
