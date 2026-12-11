package games

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/api"
	"app/handlers/settings"
)

// Show renders the game priority and exclusion lists.
func Show(r *web.Request) *web.Response {
	if api.NoAccounts(r) {
		return web.Redirect(settings.AccountsAddress)
	}

	return inertia.Render("Games", inertia.Props{
		"games":    api.CurrentGames(r),
		"settings": api.CurrentSettings(r),
	})
}
