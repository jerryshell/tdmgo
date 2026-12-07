package feature_test

import (
	"testing"

	"app/models"
	"app/services"
	"app/tests"
)

func TestClaimRecordsReachTheDatabaseFromTheApplicationContext(t *testing.T) {
	client := tests.New(t)

	// The engine runs outside a request, so claim writes must work with the
	// application context (this is the call that used to panic).
	ctx := client.Context()
	miner := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	err := miner.StoreClaims(ctx, id, []models.Claim{{
		DropID:     "drop-test-1",
		DropName:   "Test Drop",
		CampaignID: "campaign-test-1",
		Game:       "Test Game",
		Rewards:    "Test Reward",
	}})
	if err != nil {
		t.Fatalf("StoreClaims() error = %v", err)
	}

	client.GetJSON("/api/claims").AssertOK().AssertJSONPath("claims.0.drop_name", "Test Drop")
}
