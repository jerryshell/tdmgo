package dashboard

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/api"
	"app/handlers/settings"
)

// Show renders the dashboard with the current miner state, so the first paint
// already holds real data.
func Show(r *web.Request) *web.Response {
	if api.NoAccounts(r) {
		return web.Redirect(settings.AccountsAddress)
	}

	status := api.CurrentStatus(r)

	return inertia.Render("Dashboard", inertia.Props{"status": status})
}
