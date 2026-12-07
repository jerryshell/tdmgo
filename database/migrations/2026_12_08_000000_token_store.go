package migrations

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/schema"

	"app/miner"
)

// tokenStore moves an install from a stored cookie jar to a stored token.
//
// The jar was the credential an early version shipped with: a whole aiohttp
// file copied from another tool. The miner only ever read one value out of it,
// the www.twitch.tv auth token, so this migration keeps that value and drops the
// rest. A jar that carries no usable token is dropped, which leaves the account
// signed out and asks for a fresh sign-in instead of keeping a row nothing can
// read.
func tokenStore(ctx context.Context) error {
	if err := schema.Create(ctx, "account_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("account_id").Unique().Constrained().CascadeOnDelete()
		table.Text("token")
		table.Timestamps()
	}); err != nil {
		return err
	}

	type storedJar struct {
		AccountID int64
		Jar       string
	}

	jars, err := db.Select[storedJar](ctx, "select account_id, jar from account_jars")
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		for _, jar := range jars {
			token := authToken(jar.Jar)
			if token == "" {
				continue
			}

			now := time.Now().UTC()

			if _, err := db.Exec(ctx, `insert into account_tokens (account_id, token, created_at, updated_at)
				values (?, ?, ?, ?)
				on conflict (account_id) do nothing`, jar.AccountID, token, now, now); err != nil {
				return err
			}
		}

		_, err := db.Exec(ctx, "drop table account_jars")

		return err
	})
}

// authToken reads the www.twitch.tv auth-token out of the aiohttp cookie jar
// this migration retires, or "" when the jar carries none. It is the last code
// that knows the format, and it exists only to end it.
func authToken(raw string) string {
	var jar map[string]map[string]struct {
		Value string `json:"value"`
	}

	if err := json.Unmarshal([]byte(raw), &jar); err != nil {
		return ""
	}

	var token string

	for key, group := range jar {
		// Keys look like "www.twitch.tv|" (with path) or "www.twitch.tv";
		// some tools write a leading dot.
		domain, _, _ := strings.Cut(key, "|")
		domain = strings.TrimPrefix(domain, ".")

		if domain != "www.twitch.tv" && domain != "twitch.tv" {
			continue
		}

		cookie := group["auth-token"]
		if cookie.Value == "" {
			continue
		}

		token = cookie.Value
		if domain == "www.twitch.tv" {
			break
		}
	}

	if token == "" {
		return ""
	}

	// The jar may hold a token in a shape Twitch no longer issues; a sign-in
	// then asks for a new one instead of storing what cannot work.
	if _, err := miner.ParseToken(token); err != nil {
		return ""
	}

	return token
}
