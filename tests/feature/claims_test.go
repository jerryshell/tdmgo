package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/date"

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

	client.GetJSON("/api/claims").AssertOK().
		AssertJSONPath("claims.0.drop_name", "Test Drop").
		AssertJSONPath("claims.0.game_slug", "")
}

// TestClaimedTodayFollowsTheApplicationClock guards the day boundary: it read
// the process clock, so a test could not move a claim into yesterday, and the
// "claimed today" count depended on which minute the suite happened to run in.
func TestClaimedTodayFollowsTheApplicationClock(t *testing.T) {
	client := tests.New(t)

	id := defaultAccountID(t, client)

	if err := services.From(client.Context()).Miner.StoreClaims(client.Context(), id, []models.Claim{{
		DropID:     "drop-clock-1",
		DropName:   "Clock Drop",
		CampaignID: "campaign-clock-1",
		Game:       "Clock Game",
		Rewards:    "Clock Reward",
		ClaimedAt:  date.Now(client.Context()),
	}}); err != nil {
		t.Fatalf("StoreClaims() error = %v", err)
	}

	client.GetJSON("/api/status").AssertJSONPath("claimed_today", 1)

	// A day later the same claim is history, not today's work.
	client.Travel(24 * time.Hour)
	client.GetJSON("/api/status").AssertJSONPath("claimed_today", 0)
}

// TestAClaimRowShowsTheImageOfItsReward checks the dashboard's claim rows: the
// image of the reward a claim names is joined at read time from the inventory's
// claimed rewards, so nothing about it is stored.
func TestAClaimRowShowsTheImageOfItsReward(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	image := "https://static-cdn.jtvnw.net/twitch-quests-assets/REWARD/lantern.png"

	// A reward holds its own image, and the claim names two rewards: the join
	// takes the first one the inventory knows.
	service.Engine(ctx, id).SetRewardImages(map[string]string{"Lantern": image})

	if err := service.StoreClaims(ctx, id, []models.Claim{{
		DropID:     "drop-reward-image",
		DropName:   "Lantern Drop",
		CampaignID: "campaign-reward-image",
		Game:       "Test Game",
		Rewards:    "Old Hat, Lantern",
	}}); err != nil {
		t.Fatalf("StoreClaims() error = %v", err)
	}

	client.GetJSON("/api/claims").AssertOK().AssertJSONPath("claims.0.image_url", image)
}

// TestAClaimRowWithoutAKnownRewardKeepsAnEmptyImage checks the fallback: a
// reward the inventory does not name answers an empty address, so the row draws
// the game's cover, which is what it drew before the image existed.
func TestAClaimRowWithoutAKnownRewardKeepsAnEmptyImage(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	service.Engine(ctx, id).SetRewardImages(map[string]string{
		"Lantern": "https://static-cdn.jtvnw.net/twitch-quests-assets/REWARD/lantern.png",
	})

	if err := service.StoreClaims(ctx, id, []models.Claim{{
		DropID:     "drop-unknown-reward",
		DropName:   "Unknown Drop",
		CampaignID: "campaign-unknown-reward",
		Game:       "Test Game",
		Rewards:    "Reward Nobody Named",
	}}); err != nil {
		t.Fatalf("StoreClaims() error = %v", err)
	}

	client.GetJSON("/api/claims").AssertOK().AssertJSONPath("claims.0.image_url", "")
}
