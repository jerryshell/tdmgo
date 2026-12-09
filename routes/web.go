package routes

import (
	"net/http"

	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/handlers/accounts"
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
	route.Get("/accounts", accounts.Show).Name("accounts")

	// The way in. Both paths stay reachable without a token.
	route.Get("/access", gate.Show).Name("access")
	route.Post("/access", gate.Store)
	route.Post("/access/logout", gate.Destroy)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
