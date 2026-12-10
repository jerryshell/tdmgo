package miner

import (
	"testing"
	"time"
)

// TestAClaimOnTheLastDropKeepsMining checks that a claim arriving over the
// websocket does not leave the miner with nothing to do. The claim runs on the
// websocket's goroutine, beside the mining loop, and it used to clear the
// campaign as well as the drop: the loop then saw no campaign at all, idled for
// thirty seconds at a time, and did not reach the next campaign of the ranking
// until the refresh interval ended.
func TestAClaimOnTheLastDropKeepsMining(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})

	finishing := testCampaign("campaign-1", "First", time.Hour, 60, 60)
	finishing.Drops[0].ClaimID = "instance-1"

	waiting := testCampaign("campaign-2", "Second", 2*time.Hour, 60, 0)

	engine.campaigns = []Campaign{finishing, waiting}
	engine.ranked = []Campaign{finishing, waiting}

	held := finishing
	engine.campaign = &held
	engine.drop = &finishing.Drops[0]

	channel := Channel{ID: "1", Login: "one", DisplayName: "One", Online: true, Game: finishing.Game}
	engine.channel = &channel

	engine.markClaimedInInventory(finishing.Drops[0].ID)

	if engine.campaign == nil {
		t.Fatal("the claim left no campaign, so the miner idles until the next refresh")
	}

	if engine.campaign.ID != waiting.ID {
		t.Fatalf("campaign after the claim = %s, want the next ranked campaign %s", engine.campaign.ID, waiting.ID)
	}

	if engine.drop == nil || engine.drop.ID != waiting.Drops[0].ID {
		t.Fatalf("drop after the claim = %v, want %s", engine.drop, waiting.Drops[0].ID)
	}
}

// TestAClaimOnACampaignWithDropsLeftKeepsIt checks the other half: a campaign
// that still has an earnable drop stays where it is, so a claim does not move
// the miner off a campaign it can keep working on.
func TestAClaimOnACampaignWithDropsLeftKeepsIt(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})

	campaign := testCampaign("campaign-1", "First", time.Hour, 60, 60)
	campaign.Drops[0].ClaimID = "instance-1"
	next := Drop{
		ID:              "drop-2",
		Name:            "Second drop",
		StartsAt:        time.Now().Add(-time.Hour),
		EndsAt:          time.Now().Add(time.Hour),
		RequiredMinutes: 120,
	}
	campaign.Drops = append(campaign.Drops, next)

	other := testCampaign("campaign-2", "Second", 2*time.Hour, 60, 0)

	engine.campaigns = []Campaign{campaign, other}
	engine.ranked = []Campaign{campaign, other}

	held := campaign
	engine.campaign = &held
	engine.drop = &campaign.Drops[0]

	engine.markClaimedInInventory(campaign.Drops[0].ID)

	if engine.campaign == nil || engine.campaign.ID != campaign.ID {
		t.Fatalf("campaign after the claim = %v, want it to stay on %s", engine.campaign, campaign.ID)
	}

	if engine.drop == nil || engine.drop.ID != next.ID {
		t.Fatalf("drop after the claim = %v, want %s", engine.drop, next.ID)
	}
}

// TestAManualSwitchAndTheMiningLoopDoNotRaceTheStreak checks that the silent
// beat counter is written under the engine's mutex. A manual switch comes from
// an HTTP handler and clears the streak while the mining loop counts it.
func TestAManualSwitchAndTheMiningLoopDoNotRaceTheStreak(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})

	campaign := testCampaign("campaign-1", "First", time.Hour, 60, 0)

	engine.campaigns = []Campaign{campaign}
	engine.ranked = []Campaign{campaign}

	held := campaign
	engine.campaign = &held

	channel := Channel{ID: "1", Login: "one", DisplayName: "One", Online: true, Game: campaign.Game}
	engine.channel = &channel
	engine.channels = map[string]Channel{channel.ID: channel}

	done := make(chan struct{})

	go func() {
		defer close(done)

		for range 500 {
			engine.noteProgress(channel, false)
		}
	}()

	for range 500 {
		if err := engine.WatchChannel(channel.ID); err != nil {
			t.Fatalf("WatchChannel() error = %v", err)
		}
	}

	<-done
}

// TestAClaimDuringARefreshIsNotRankedAgain checks the inventory a refresh
// fetched before a claim landed. Its copy of the granted drop still says the
// drop is earnable, so ranking it as it stands picks a campaign the miner
// cannot earn from until the next interval.
func TestAClaimDuringARefreshIsNotRankedAgain(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	granted := testCampaign("campaign-1", "First", time.Hour, 60, 60)
	granted.Drops[0].ClaimID = "instance-1"

	// The stale copy a refresh fetched before the claim: unclaimed, unfinished.
	stale := granted
	stale.Drops = append([]Drop(nil), granted.Drops...)
	stale.Drops[0].Claimed = false
	stale.Drops[0].ClaimID = ""
	stale.Drops[0].CurrentMinutes = 0

	other := testCampaign("campaign-2", "Second", 2*time.Hour, 60, 0)

	// The claim landed while the inventory was in flight.
	engine.claimedIDs[granted.Drops[0].ID] = true

	reconcile([]Campaign{stale, other}, engine.claimedSnapshot())

	ranked := engine.rankedCampaigns([]Campaign{stale, other})

	for _, campaign := range ranked {
		if _, ok := campaign.EarnableDrop(time.Now()); ok && campaign.ID == granted.ID {
			t.Fatalf("the ranking still offers %s, whose only drop Twitch already granted", campaign.ID)
		}
	}

	campaign, drop := engine.chooseCampaign([]Campaign{stale, other})
	if campaign == nil || campaign.ID != other.ID {
		t.Fatalf("campaign selected = %v, want the earnable %s", campaign, other.ID)
	}

	if drop == nil || drop.ID != other.Drops[0].ID {
		t.Fatalf("drop selected = %v, want %s", drop, other.Drops[0].ID)
	}
}

// TestARefreshWithoutAClaimRanksTheInventoryAsItIs keeps the other half honest:
// the reconcile step must not invent claims.
func TestARefreshWithoutAClaimRanksTheInventoryAsItIs(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	campaign := testCampaign("campaign-1", "First", time.Hour, 60, 30)

	reconcile([]Campaign{campaign}, engine.claimedSnapshot())

	if campaign.Drops[0].Claimed {
		t.Fatal("a drop nobody claimed was marked claimed")
	}

	if campaign.Drops[0].CurrentMinutes != 30 {
		t.Fatalf("CurrentMinutes = %d, want the fetched 30", campaign.Drops[0].CurrentMinutes)
	}
}
