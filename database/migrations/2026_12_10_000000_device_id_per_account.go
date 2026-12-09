package migrations

import (
	"context"

	"go.laravel.com/db"
)

// deviceIDPerAccount makes the device ID a fact of the account.
//
// The ID lives in the settings row of the account it belongs to, and this
// migration only removes the install-wide row an earlier version kept: one ID
// behind every account tells Twitch that all of them are the same device, which
// is the bug this ends. The row is dropped rather than copied into each
// account, because a copy would keep the same ID on every account and change
// nothing but its address. Each account mints its own ID the first time it asks
// for one, so the accounts become separate devices from that moment on.
func deviceIDPerAccount(ctx context.Context) error {
	_, err := db.Exec(ctx, "delete from settings where account_id = ? and key = ?", 0, "device_id")

	return err
}
