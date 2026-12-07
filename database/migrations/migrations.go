package migrations

import "go.laravel.com/db"

// All is the schema an install starts from. One migration is the whole history
// of the project before its first release.
var All = []db.Migration{
	{Name: "2026_12_07_000000_init", Run: initSchema},
}
