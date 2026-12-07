package routes

import (
	"go.laravel.com/config"
	"go.laravel.com/routing"

	"app/handlers/api"
)

// API registers the JSON endpoints the web interface calls. Reads and miner
// actions take ?account=ID and default to the default account; accounts are
// managed as their own resource.
func API(route *routing.Router, cfg *config.Config) {
	route.Get("/tokens", api.Tokens)
	route.Post("/tokens", api.StoreToken)
	route.Put("/tokens/{token}", api.UpdateToken)
	route.Delete("/tokens/{token}", api.DestroyToken)

	route.Get("/accounts", api.Accounts)
	route.Post("/accounts", api.StoreAccount)
	route.Put("/accounts/{account}", api.UpdateAccount)
	route.Delete("/accounts/{account}", api.DeleteAccount)

	route.Post("/accounts/{account}/cookies", api.AccountCookies)
	route.Post("/accounts/{account}/logout", api.AccountLogout)

	route.Post("/accounts/{account}/miner/start", api.AccountStart)
	route.Post("/accounts/{account}/miner/pause", api.AccountPause)
	route.Post("/accounts/{account}/miner/refresh", api.AccountRefresh)

	route.Post("/accounts/{account}/device", api.AccountStartDeviceLogin)
	route.Get("/accounts/{account}/device", api.AccountDeviceLoginState)
	route.Delete("/accounts/{account}/device", api.AccountCancelDeviceLogin)

	route.Get("/status", api.ShowStatus)
	route.Get("/campaigns", api.Campaigns)
	route.Get("/games", api.Games)
	route.Get("/channels", api.Channels)
	route.Post("/channels/watch", api.WatchChannel)
	route.Get("/claims", api.Claims)

	route.Get("/settings", api.Settings)
	route.Put("/settings", api.UpdateSettings)

	route.Post("/miner/start", api.Start)
	route.Post("/miner/pause", api.Pause)
	route.Post("/miner/refresh", api.Refresh)

	route.Get("/logs", api.Logs)
	route.Get("/diagnostics", api.Diagnostics)
	route.Get("/logs/stream", api.LogStream)

	route.Post("/cookies", api.Cookies)

	route.Post("/login/device", api.StartDeviceLogin)
	route.Get("/login/device", api.DeviceLoginState)
	route.Delete("/login/device", api.CancelDeviceLogin)
	route.Post("/logout", api.Logout)
}
