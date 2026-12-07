package miner

import (
	"testing"
	"time"
)

// TestACampaignInProgressSurvivesItsExpiredStatus checks rule 2's exception: the
// dashboard drops a campaign whose status is expired, but one Twitch still
// lists as in progress keeps its unclaimed drops claimable.
func TestACampaignInProgressSurvivesItsExpiredStatus(t *testing.T) {
	t.Parallel()

	now := time.Now()

	drop := map[string]any{
		"id": "drop-1", "name": "Drop", "requiredMinutesWatched": 30,
		"startAt": now.Add(-48 * time.Hour).Format(time.RFC3339),
		"endAt":   now.Add(-time.Hour).Format(time.RFC3339),
		"self": map[string]any{
			"isClaimed":             false,
			"currentMinutesWatched": 30,
			"dropInstanceID":        "instance-1",
		},
	}

	// The campaign ended an hour ago, inside the claim window, and Twitch
	// still lists it as in progress.
	campaign := map[string]any{
		"id": "campaign-1", "name": "Ended", "status": "EXPIRED",
		"startAt":        now.Add(-48 * time.Hour).Format(time.RFC3339),
		"endAt":          now.Add(-time.Hour).Format(time.RFC3339),
		"game":           map[string]any{"id": "1", "name": "Game"},
		"timeBasedDrops": []any{drop},
	}

	inProgress := map[string]any{"currentUser": map[string]any{"inventory": map[string]any{
		"dropCampaignsInProgress": []any{campaign},
	}}}

	campaigns, err := ParseInventoryResponses(inProgress, nil, nil)
	if err != nil {
		t.Fatalf("ParseInventoryResponses() error = %v", err)
	}

	if len(campaigns) != 1 || len(campaigns[0].Drops) != 1 {
		t.Fatalf("campaigns = %+v, want the in-progress campaign and its drop", campaigns)
	}

	if got := campaigns[0].Drops[0]; got.ClaimID != "instance-1" || !got.CanClaim(now) {
		t.Fatalf("drop = %+v, want it claimable from the campaign in progress", got)
	}

	// The same status on the dashboard alone is an ended campaign, so it is not
	// kept: the wallet would grow with campaigns nobody can earn in.
	dashboard := map[string]any{"currentUser": map[string]any{"dropCampaigns": []any{campaign}}}

	campaigns, err = ParseInventoryResponses(nil, dashboard, nil)
	if err != nil {
		t.Fatalf("ParseInventoryResponses() error = %v", err)
	}

	if len(campaigns) != 0 {
		t.Fatalf("campaigns = %+v, want the expired dashboard campaign dropped", campaigns)
	}
}
