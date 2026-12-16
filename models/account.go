package models

import (
	"time"

	"go.laravel.com/model"
)

// DefaultAccountName is the label the migration seeds the default account
// with. It is only a starting name: the IsDefault flag carries the identity,
// so the account can be renamed and deleted like any other.
const DefaultAccountName = "default"

// Account is one Twitch identity the miner can mine for. Settings, claims, and
// the Twitch token belong to one account; the interface language stays global.
type Account struct {
	model.Model

	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	IsDefault bool      `json:"is_default" db:",default"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AccountToken is one account's Twitch access token. It lives in the database,
// one row per account, so deleting the account takes the credential with it and
// no file is left behind. It holds a credential, so it never serializes: account
// JSON and every API response stay free of it.
type AccountToken struct {
	model.Model

	ID        int64     `json:"id"`
	AccountID int64     `json:"account_id"`
	Token     string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
