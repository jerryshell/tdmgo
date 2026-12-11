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

// inventoryCampaign builds the campaign shell the inventory and dashboard
// responses carry, with one drop.
func inventoryCampaign(id, status string, startsAt, endsAt time.Time) map[string]any {
	drop := map[string]any{
		"id": "drop-" + id, "name": "Drop", "requiredMinutesWatched": 30,
		"startAt": startsAt.Format(time.RFC3339),
		"endAt":   endsAt.Format(time.RFC3339),
	}

	return map[string]any{
		"id": id, "name": "Campaign " + id, "status": status,
		"startAt":        startsAt.Format(time.RFC3339),
		"endAt":          endsAt.Format(time.RFC3339),
		"game":           map[string]any{"id": "game-" + id, "name": "Game " + id},
		"timeBasedDrops": []any{drop},
	}
}

// dashboardOf wraps campaigns in the dashboard response the parse reads.
func dashboardOf(campaigns ...map[string]any) map[string]any {
	list := make([]any, 0, len(campaigns))
	for _, campaign := range campaigns {
		list = append(list, campaign)
	}

	return map[string]any{"currentUser": map[string]any{"dropCampaigns": list}}
}

// TestTheInventoryOrderPutsARunningCampaignFirst checks the rule the pages read:
// the campaigns that run now first, then the one that ends first.
func TestTheInventoryOrderPutsARunningCampaignFirst(t *testing.T) {
	t.Parallel()

	now := time.Now()

	later := inventoryCampaign("later", "ACTIVE", now.Add(-time.Hour), now.Add(6*time.Hour))
	sooner := inventoryCampaign("sooner", "ACTIVE", now.Add(-time.Hour), now.Add(2*time.Hour))
	upcoming := inventoryCampaign("upcoming", "UPCOMING", now.Add(24*time.Hour), now.Add(48*time.Hour))

	campaigns, err := ParseInventoryResponses(nil, dashboardOf(upcoming, later, sooner), nil)
	if err != nil {
		t.Fatalf("ParseInventoryResponses() error = %v", err)
	}

	want := []string{"sooner", "later", "upcoming"}

	if len(campaigns) != len(want) {
		t.Fatalf("campaigns = %d, want %d", len(campaigns), len(want))
	}

	for index, id := range want {
		if campaigns[index].ID != id {
			t.Fatalf("campaigns = %v, want %v", idsOf(campaigns), want)
		}
	}
}

// TestTheInventoryOrderIsDeterministicWhenCampaignsEndTogether guards the tie.
// Twitch ends many campaigns at the same minute, and the merged list comes from
// a map, so an unordered tie moved the rows between two polls: the inventory
// list jumped and the dashboard's preview named a different three.
func TestTheInventoryOrderIsDeterministicWhenCampaignsEndTogether(t *testing.T) {
	t.Parallel()

	now := time.Now()
	ends := now.Add(3 * time.Hour)

	first := inventoryCampaign("a", "ACTIVE", now.Add(-time.Hour), ends)
	second := inventoryCampaign("b", "ACTIVE", now.Add(-time.Hour), ends)
	third := inventoryCampaign("c", "ACTIVE", now.Add(-time.Hour), ends)

	var got []string

	// The map the parse merges into iterates in no order, and the phone polls
	// this list twice a minute, so the same inventory is parsed many times.
	for attempt := range 20 {
		input := []map[string]any{first, second, third}

		if attempt%2 == 1 {
			input = []map[string]any{third, second, first}
		}

		campaigns, err := ParseInventoryResponses(nil, dashboardOf(input...), nil)
		if err != nil {
			t.Fatalf("ParseInventoryResponses() error = %v", err)
		}

		order := idsOf(campaigns)

		if got == nil {
			got = order
			continue
		}

		for index, id := range got {
			if order[index] != id {
				t.Fatalf("attempt %d: campaigns = %v, want %v", attempt, order, got)
			}
		}
	}

	// The tie is broken by the campaign ID, which is a total order.
	if got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Fatalf("campaigns = %v, want a, b, c", got)
	}
}

// idsOf names the campaigns of a list, for a failure that fits on one line.
func idsOf(campaigns []Campaign) []string {
	ids := make([]string, 0, len(campaigns))
	for _, campaign := range campaigns {
		ids = append(ids, campaign.ID)
	}

	return ids
}

// TestTheInventoryKeepsTheImageOfEachClaimedReward checks that the reward the
// account was granted keeps its own image beside the awarded time the claimed
// drops are read from: a claim row joins that image as it is read.
func TestTheInventoryKeepsTheImageOfEachClaimedReward(t *testing.T) {
	t.Parallel()

	inventory := fixtureMap(t, "inventory.json")

	campaigns, images, err := parseInventory(inventory, nil, nil)
	if err != nil {
		t.Fatalf("parseInventory() error = %v", err)
	}

	// Twitch grants one reward twice, so the map is keyed by name and holds one
	// entry per name the fixture uses, each with the image that name wore.
	rewards := nestedList(inventory, "currentUser", "inventory", "gameEventDrops")
	if len(rewards) == 0 {
		t.Fatal("the inventory fixture carries no claimed rewards")
	}

	wanted := map[string]string{}
	for _, reward := range rewards {
		wanted[stringOr(reward["name"])] = stringOr(reward["imageURL"])
	}

	if len(images) != len(wanted) {
		t.Fatalf("parsed %d reward images, want one per %d reward name(s)", len(images), len(wanted))
	}

	for name, image := range wanted {
		if got := images[name]; got != image || got == "" {
			t.Fatalf("image of %q = %q, want %q", name, got, image)
		}
	}

	// The awarded time is still read from that same pass, so the parse did not
	// trade one half for the other.
	claimed := 0
	for _, campaign := range campaigns {
		for _, drop := range campaign.Drops {
			if drop.Claimed {
				claimed++
			}
		}
	}

	if claimed == 0 {
		t.Fatal("no drop is claimed, so the parse lost the awarded times")
	}
}
