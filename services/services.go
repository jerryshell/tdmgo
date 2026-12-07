package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/internal/minerapp"
)

// Services holds the dependencies shared by handlers, commands, and ticks.
type Services struct {
	// Miner owns the mining engine and its storage.
	Miner *minerapp.Service
}

// New builds the services once, after Laravel builds its own subsystems.
func New(env *config.Env, app *laravel.App) Services {
	return Services{Miner: minerapp.New(env, app)}
}

// From returns the services attached to the context.
func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
