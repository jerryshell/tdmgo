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
	route.Get("/", dashboard.Show)
	route.Get("/inventory", inventory.Show)
	route.Get("/games", games.Show)
	route.Get("/logs", logs.Show)
	route.Get("/settings", settings.Show)
	route.Get("/accounts", accounts.Show)

	// The way in. Both paths stay reachable without a token.
	route.Get("/access", gate.Show)
	route.Post("/access", gate.Store)
	route.Post("/access/logout", gate.Destroy)

	route.Fallback(func(*web.Request) *web.Response {
		return web.Abort(http.StatusNotFound)
	})
}
