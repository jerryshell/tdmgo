package migrations

import "go.laravel.com/db"

// All is the schema an install starts from. The init migration is the whole
// history of the project before its first release; every change since then is a
// migration of its own beside it.
var All = []db.Migration{
	{Name: "2026_12_07_000000_init", Run: initSchema},
	{Name: "2026_12_08_000000_token_store", Run: tokenStore},
	{Name: "2026_12_10_000000_device_id_per_account", Run: deviceIDPerAccount},
}
