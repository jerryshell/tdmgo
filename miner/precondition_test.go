package miner

import (
	"testing"
	"time"
)

func TestEarnableDropWaitsForItsPrecondition(t *testing.T) {
	t.Parallel()

	now := time.Now()
	first := Drop{
		ID:              "first",
		StartsAt:        now.Add(-time.Hour),
		EndsAt:          now.Add(time.Hour),
		RequiredMinutes: 30,
	}
	second := Drop{
		ID:              "second",
		StartsAt:        now.Add(-time.Hour),
		EndsAt:          now.Add(time.Hour),
		RequiredMinutes: 10,
		PreconditionIDs: []string{"first"},
	}
	campaign := Campaign{Drops: []Drop{first, second}}

	drop, ok := campaign.EarnableDrop(now)
	if !ok || drop.ID != "first" {
		t.Fatalf("drop = %q (%v), want the precondition drop first", drop.ID, ok)
	}

	// Once the precondition is claimed, the shorter chained drop is the one to
	// work on.
	first.Claimed = true
	campaign.Drops = []Drop{first, second}

	drop, ok = campaign.EarnableDrop(now)
	if !ok || drop.ID != "second" {
		t.Fatalf("drop = %q (%v), want the chained drop after its precondition", drop.ID, ok)
	}
}

func TestPreconditionsMetTreatsUnknownDropsAsUnmet(t *testing.T) {
	t.Parallel()

	campaign := Campaign{Drops: []Drop{{ID: "second", PreconditionIDs: []string{"missing"}}}}

	if campaign.PreconditionsMet(campaign.Drops[0]) {
		t.Fatal("a precondition that is not in the campaign must block the drop")
	}
}
