package miner

import (
	"testing"
	"time"
)

func TestChooseCampaignPrefersTheCampaignEndingSoonest(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	later := testCampaign("later", "Later Game", 180*time.Minute, 120, 0)
	sooner := testCampaign("sooner", "Sooner Game", 60*time.Minute, 120, 0)

	campaign, _ := engine.chooseCampaign([]Campaign{later, sooner})

	if campaign == nil || campaign.ID != "sooner" {
		t.Fatalf("campaign = %v, want the one ending soonest", campaign)
	}
}

func TestChooseCampaignHonoursThePriorityList(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{
		PriorityMode: PriorityEndingSoonest,
		Priority:     []string{"Preferred Game"},
	}})

	sooner := testCampaign("sooner", "Sooner Game", 60*time.Minute, 120, 0)
	preferred := testCampaign("preferred", "Preferred Game", 300*time.Minute, 120, 0)

	campaign, _ := engine.chooseCampaign([]Campaign{sooner, preferred})

	if campaign == nil || campaign.ID != "preferred" {
		t.Fatalf("campaign = %v, want the priority game even though it ends later", campaign)
	}
}

func TestChooseCampaignPriorityOnlySkipsOtherGames(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{
		PriorityMode: PriorityOnly,
		Priority:     []string{"Preferred Game"},
	}})

	sooner := testCampaign("sooner", "Sooner Game", 60*time.Minute, 120, 0)
	preferred := testCampaign("preferred", "Preferred Game", 300*time.Minute, 120, 0)

	campaign, _ := engine.chooseCampaign([]Campaign{sooner, preferred})

	if campaign == nil || campaign.ID != "preferred" {
		t.Fatalf("campaign = %v, want only the priority game to be considered", campaign)
	}

	// With no priority game available, priority_only mines nothing.
	campaign, _ = engine.chooseCampaign([]Campaign{sooner})

	if campaign != nil {
		t.Fatalf("campaign = %v, want none under priority_only", campaign)
	}
}

func TestChooseCampaignSkipsExcludedGames(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{
		PriorityMode: PriorityEndingSoonest,
		Exclude:      []string{"Sooner Game"},
	}})

	sooner := testCampaign("sooner", "Sooner Game", 60*time.Minute, 120, 0)
	later := testCampaign("later", "Later Game", 180*time.Minute, 120, 0)

	campaign, _ := engine.chooseCampaign([]Campaign{sooner, later})

	if campaign == nil || campaign.ID != "later" {
		t.Fatalf("campaign = %v, want the excluded game to be skipped", campaign)
	}
}

func TestChooseCampaignLowAvailabilityPicksTheTightestSchedule(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityLowAvailability}})

	// Room to spare: 100 minutes left, 10 needed (availability 10).
	relaxed := testCampaign("relaxed", "Relaxed Game", 100*time.Minute, 10, 0)
	// Tight: 30 minutes left, 20 needed (availability 1.5).
	tight := testCampaign("tight", "Tight Game", 30*time.Minute, 20, 0)

	campaign, _ := engine.chooseCampaign([]Campaign{relaxed, tight})

	if campaign == nil || campaign.ID != "tight" {
		t.Fatalf("campaign = %v, want the campaign with the least availability", campaign)
	}
}

// testCampaign builds an active campaign with one drop that can still be
// progressed.
func testCampaign(id, game string, endsIn time.Duration, required, watched int) Campaign {
	now := time.Now()

	return Campaign{
		ID:       id,
		Name:     game,
		Game:     Game{Name: game, Slug: "slug-" + id},
		Status:   "ACTIVE",
		Linked:   true,
		StartsAt: now.Add(-time.Hour),
		EndsAt:   now.Add(endsIn),
		Drops: []Drop{{
			ID:              id + "-drop",
			Name:            "Drop",
			StartsAt:        now.Add(-time.Hour),
			EndsAt:          now.Add(endsIn),
			RequiredMinutes: required,
			CurrentMinutes:  watched,
		}},
	}
}

func TestACampaignThatEndedLeavesTheRanking(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	ended := testCampaign("ended", "Ended Game", -time.Minute, 30, 10)
	live := testCampaign("live", "Live Game", 30*time.Minute, 30, 10)

	campaign, _ := engine.chooseCampaign([]Campaign{ended, live})
	if campaign == nil || campaign.ID != "live" {
		t.Fatalf("campaign = %v, want only the live one", campaign)
	}

	// With nothing live, the engine reports no campaign instead of picking the
	// expired one.
	campaign, _ = engine.chooseCampaign([]Campaign{ended})
	if campaign != nil {
		t.Fatalf("campaign = %v, want none once every campaign ended", campaign)
	}

	if ranked := engine.rankedCampaigns([]Campaign{ended}); len(ranked) != 0 {
		t.Fatalf("ranked = %v, want the ended campaign excluded", ranked)
	}
}

func TestAnUnlinkedCampaignIsNeverMined(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	unlinked := testCampaign("unlinked", "Unlinked Game", 30*time.Minute, 60, 0)
	unlinked.Linked = false

	linked := testCampaign("linked", "Linked Game", 120*time.Minute, 60, 0)

	campaign, _ := engine.chooseCampaign([]Campaign{unlinked, linked})

	if campaign == nil || campaign.ID != "linked" {
		t.Fatalf("campaign = %v, want the linked one even though it ends later", campaign)
	}

	// With only unlinked campaigns, the miner idles instead of wasting minutes.
	campaign, _ = engine.chooseCampaign([]Campaign{unlinked})

	if campaign != nil {
		t.Fatalf("campaign = %v, want none while every campaign is unlinked", campaign)
	}
}

func TestBadgeCampaignsNeedTheSettingOn(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	badge := testCampaign("badge", "Badge Game", 30*time.Minute, 60, 0)
	badge.HasBadgeOrEmote = true

	plain := testCampaign("plain", "Plain Game", 120*time.Minute, 60, 0)

	campaign, _ := engine.chooseCampaign([]Campaign{badge, plain})

	if campaign == nil || campaign.ID != "plain" {
		t.Fatalf("campaign = %v, want the plain one while badges are off", campaign)
	}

	engine.UpdateSettings(Settings{PriorityMode: PriorityEndingSoonest, EnableBadgesEmotes: true})

	campaign, _ = engine.chooseCampaign([]Campaign{badge, plain})

	if campaign == nil || campaign.ID != "badge" {
		t.Fatalf("campaign = %v, want the badge one once the setting is on", campaign)
	}
}

func TestASpecialGameIsEarnedInAnyChannel(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	now := time.Now()

	// A campaign that can still be earned: active, linked, one drop open.
	active := func(game Game) Campaign {
		return Campaign{
			ID:       "campaign-1",
			Game:     game,
			Status:   "ACTIVE",
			Linked:   true,
			StartsAt: now.Add(-time.Hour),
			EndsAt:   now.Add(time.Hour),
			Drops:    []Drop{{ID: "drop-1", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour), RequiredMinutes: 60}},
		}
	}

	special := active(Game{ID: "509663", Name: "Special Events", Slug: "special-events"})
	plain := active(Game{ID: "12345", Name: "Fortnite", Slug: "fortnite"})

	another := Channel{ID: "1", Login: "a", Game: Game{Slug: "league-of-legends"}}
	ownSpecial := Channel{ID: "2", Login: "b", Game: Game{Slug: "special-events"}}
	ownPlain := Channel{ID: "3", Login: "c", Game: Game{Slug: "fortnite"}}

	// A special game pays out in a channel that plays any game.
	if !engine.channelEarns(another, special) {
		t.Fatal("a special game must be earned in a channel that plays another game")
	}

	if !engine.channelEarns(ownSpecial, special) {
		t.Fatal("a special game must also be earned in its own channel")
	}

	// Every other game needs a channel that plays it.
	if engine.channelEarns(another, plain) {
		t.Fatal("a plain game must not be earned in a channel of another game")
	}

	if !engine.channelEarns(ownPlain, plain) {
		t.Fatal("a plain game must be earned in a channel that plays it")
	}
}

func TestChooseCampaignKeepsThePriorityListOrder(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{
		PriorityMode: PriorityEndingSoonest,
		Priority:     []string{"First Game", "Second Game"},
	}})

	// The second priority game ends sooner, but the first one must win.
	second := testCampaign("second", "Second Game", 30*time.Minute, 120, 0)
	first := testCampaign("first", "First Game", 300*time.Minute, 120, 0)

	campaign, _ := engine.chooseCampaign([]Campaign{second, first})
	if campaign == nil || campaign.ID != "first" {
		t.Fatalf("campaign = %v, want the first game in the priority list", campaign)
	}
}
