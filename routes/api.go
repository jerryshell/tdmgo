package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/middleware"
	"go.laravel.com/routing"

	"app/handlers/api"
)

// API registers the JSON endpoints the web interface calls. Reads and miner
// actions take ?account=ID and default to the default account; accounts are
// managed as their own resource.
func API(route *routing.Router, cfg *config.Config) {
	route.Get("/tokens", api.Tokens)
	route.Post("/tokens", api.StoreToken)
	route.Post("/tokens/{token}/regenerate", api.RegenerateToken)
	route.Put("/tokens/{token}", api.UpdateToken)
	route.Delete("/tokens/{token}", api.DestroyToken)

	route.Get("/accounts", api.Accounts)
	route.Post("/accounts", api.StoreAccount)
	route.Put("/accounts/{account}", api.UpdateAccount)
	route.Delete("/accounts/{account}", api.DeleteAccount)

	route.Post("/accounts/{account}/sign-in", api.AccountSignIn)
	route.Post("/accounts/{account}/logout", api.AccountLogout)

	route.Post("/accounts/{account}/miner/start", api.AccountStart)
	route.Post("/accounts/{account}/miner/stop", api.AccountStop)
	route.Post("/accounts/{account}/miner/refresh", api.AccountRefresh)

	route.Get("/status", api.ShowStatus)
	route.Get("/campaigns", api.Campaigns)
	route.Get("/games", api.Games)
	route.Get("/channels", api.Channels)
	route.Post("/channels/watch", api.WatchChannel)
	route.Get("/claims", api.Claims)

	route.Get("/settings", api.Settings)
	route.Put("/settings", api.UpdateSettings)

	route.Post("/miner/start", api.Start)
	route.Post("/miner/stop", api.Stop)
	route.Post("/miner/refresh", api.Refresh)

	route.Get("/logs", api.Logs)
	route.Get("/diagnostics", api.Diagnostics)
	// The log stream is one long connection, not a call to count: the page
	// keeps it open for as long as it is watched.
	route.Get("/logs/stream", api.LogStream).Without(middleware.Throttle{})

	route.Post("/sign-in", api.SignIn)

	route.Post("/logout", api.Logout)
}
