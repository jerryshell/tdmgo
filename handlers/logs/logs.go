package logs

import (
	"strconv"

	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/api"
	"app/handlers/settings"
)

// Show renders the live log view with the newest lines already loaded.
func Show(r *web.Request) *web.Response {
	if api.NoAccounts(r) {
		return web.Redirect(settings.AccountsAddress)
	}

	account, entries := api.CurrentLogs(r, 0, 200)

	return inertia.Render("Logs", inertia.Props{
		"entries": entries,
		"account": strconv.FormatInt(account, 10),
	})
}
