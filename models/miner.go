package models

import (
	"time"

	"go.laravel.com/model"
)

// Setting stores one miner option as a JSON value, so new options can be added
// without a migration.
type Setting struct {
	model.Model

	ID        int64     `json:"id"`
	AccountID int64     `json:"account_id"`
	Key       string    `json:"key"`
	Value     string    `json:"value"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Claim records a drop the miner claimed.
type Claim struct {
	model.Model

	ID         int64     `json:"id"`
	AccountID  int64     `json:"account_id"`
	DropID     string    `json:"drop_id"`
	DropName   string    `json:"drop_name"`
	CampaignID string    `json:"campaign_id"`
	Game       string    `json:"game"`
	Rewards    string    `json:"rewards"`
	ClaimedAt  time.Time `json:"claimed_at"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}
