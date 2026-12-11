package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/dashboard"
	"app/handlers/games"
	"app/handlers/gate"
	"app/handlers/inventory"
	"app/handlers/logs"
	"app/handlers/settings"
)

func Web(route *routing.Router, cfg *config.Config) {
	route.Get("/", dashboard.Show).Name("dashboard")
	route.Get("/inventory", inventory.Show).Name("inventory")
	route.Get("/games", games.Show).Name("games")
	route.Get("/logs", logs.Show).Name("logs")
	route.Get("/settings", settings.Show).Name("settings")

	// The account list is the settings page's second view, and this path is what
	// a bookmark and the interface's links still name, so it only sends them
	// there. The name stays, because a path lives in this file alone.
	route.Get("/accounts", func(*web.Request) *web.Response {
		return web.Redirect(settings.AccountsAddress)
	}).Name("accounts")

	// The way in. Both paths stay reachable without a token.
	route.Get("/access", gate.Show).Name("access")
	route.Post("/access", gate.Store)
	route.Post("/access/logout", gate.Destroy)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
