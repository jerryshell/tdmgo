package migrations

import (
	"context"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/queue"
	"go.laravel.com/schema"
	"go.laravel.com/session"

	"app/models"
)

// initSchema creates the schema this application runs on, in one step.
//
// The project is past its first weeks, so the dozen migrations that grew this
// schema one change at a time are gone. One file states every table, index and
// the single row an install needs.
//
// An older database keeps working: the guard turns the migration into a no-op
// when the schema is already there, and the run is recorded like any other.
func initSchema(ctx context.Context) error {
	if initialized(ctx) {
		// The rows an older version recorded name migrations that no longer
		// exist. They are history, not state: drop them so the table lists the
		// migrations this binary actually has.
		_, err := db.Exec(ctx, "delete from migrations where migration != ?", initName)

		return err
	}

	// Framework tables: users with their sessions, the cache, and the queue.
	if err := schema.Create(ctx, "users", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("email").Unique()
		table.Timestamp("email_verified_at").Nullable()
		table.String("password")
		table.RememberToken()
		table.Timestamps()
	}); err != nil {
		return err
	}

	if err := session.CreateTable(ctx); err != nil {
		return err
	}

	if err := cache.CreateTables(ctx); err != nil {
		return err
	}

	if err := queue.CreateTables(ctx); err != nil {
		return err
	}

	// One row per Twitch account, oldest first. The flag names the account the
	// interface opens, so it survives a rename.
	if err := schema.Create(ctx, "accounts", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Unique()
		table.Timestamps()
		table.Boolean("is_default").Default(false)
	}); err != nil {
		return err
	}

	now := time.Now().UTC()
	if _, err := db.Exec(ctx,
		"insert into accounts (name, is_default, created_at, updated_at) values (?, ?, ?, ?)",
		models.DefaultAccountName, true, now, now,
	); err != nil {
		return err
	}

	// Settings split by what they describe: rows in the account's bucket belong
	// to that account, rows in bucket 0 belong to the machine.
	if err := schema.Create(ctx, "settings", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("account_id")
		table.String("key")
		table.Text("value")
		table.Timestamps()

		table.Unique("account_id", "key")
		table.Index("account_id")
	}); err != nil {
		return err
	}

	// A claim is written once per drop per account, keyed so a repeat is free.
	if err := schema.Create(ctx, "claims", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("account_id")
		table.String("drop_id")
		table.String("drop_name")
		table.String("campaign_id")
		table.String("game")
		table.String("rewards")
		table.Timestamp("claimed_at")
		table.Timestamps()

		table.Unique("account_id", "drop_id")
		table.Index("claimed_at")
	}); err != nil {
		return err
	}

	// The credential a sign-in leaves, as the cookie jar the first release
	// shipped with. 2026_12_08_000000 replaces it with a stored token.
	if err := schema.Create(ctx, "account_jars", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("account_id").Unique().Constrained().CascadeOnDelete()
		table.Text("jar")
		table.Timestamps()
	}); err != nil {
		return err
	}

	// Access tokens: the digest answers a request, the sealed text lets an
	// administrator read a token back.
	if err := schema.Create(ctx, "access_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.String("name")
		table.String("role")
		table.String("token_hash").Unique()
		table.Text("token_text").Nullable()
		table.Timestamp("last_used_at").Nullable()
		table.Timestamps()
	}); err != nil {
		return err
	}

	return secureDatabaseFile(ctx)
}

// initName is this migration's name, as the framework records it.
const initName = "2026_12_07_000000_init"

// initialized reports whether this database already carries the schema, which
// is the case for an install that ran the migrations this file replaces.
func initialized(ctx context.Context) bool {
	tables, err := db.SelectOne[int64](ctx,
		"select count(*) from sqlite_master where type = 'table' and name = ?", "accounts")

	return err == nil && tables > 0
}

// secureDatabaseFile tightens the SQLite file, which holds cookie jars and
// access tokens, to owner-only permissions.
func secureDatabaseFile(ctx context.Context) error {
	cfg := config.From(ctx)

	return ChmodDatabaseFile(cfg.Database.URL, cfg.App.BasePath)
}
