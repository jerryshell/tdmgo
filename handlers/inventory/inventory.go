package inventory

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/api"
)

// Show renders the campaign inventory.
func Show(r *web.Request) *web.Response {
	if api.NoAccounts(r) {
		return web.Redirect("/accounts")
	}

	return inertia.Render("Inventory", inertia.Props{
		"campaigns": api.CurrentCampaigns(r),
	})
}
