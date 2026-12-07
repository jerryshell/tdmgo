package models

import "time"

// DefaultAccountName is the label the migration seeds the default account
// with. It is only a starting name: the IsDefault flag carries the identity,
// so the account can be renamed and deleted like any other.
const DefaultAccountName = "default"

// Account is one Twitch identity the miner can mine for. Settings, claims, and
// the cookie jar belong to one account; the interface language stays global.
type Account struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	IsDefault bool      `json:"is_default" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AccountJar is one account's cookie jar, stored in the database so every
// account can be deleted freely without leaving a jar file behind. Jar holds
// the OAuth token, so it never serializes: Account JSON and every API response
// stay free of credentials.
type AccountJar struct {
	ID        int64     `json:"id"`
	AccountID int64     `json:"account_id"`
	Jar       string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
