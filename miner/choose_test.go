package miner

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestChooseCampaignPrefersTheCampaignEndingSoonest(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	later := testCampaign("later", "Later Game", 180*time.Minute, 120, 0)
	sooner := testCampaign("sooner", "Sooner Game", 60*time.Minute, 20, 0)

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

	sooner := testCampaign("sooner", "Sooner Game", 60*time.Minute, 20, 0)
	preferred := testCampaign("preferred", "Preferred Game", 300*time.Minute, 120, 0)

	campaign, _ := engine.chooseCampaign([]Campaign{sooner, preferred})

	if campaign == nil || campaign.ID != "preferred" {
		t.Fatalf("campaign = %v, want the priority game even though it ends later", campaign)
	}
}

func TestChooseCampaignPriorityOnlySkipsOtherGames(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{
		PriorityOnly: true,
		Priority:     []string{"Preferred Game"},
	}})

	sooner := testCampaign("sooner", "Sooner Game", 60*time.Minute, 120, 0)
	preferred := testCampaign("preferred", "Preferred Game", 300*time.Minute, 20, 0)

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
	later := testCampaign("later", "Later Game", 180*time.Minute, 20, 0)

	campaign, _ := engine.chooseCampaign([]Campaign{sooner, later})

	if campaign == nil || campaign.ID != "later" {
		t.Fatalf("campaign = %v, want the excluded game to be skipped", campaign)
	}
}

func TestChooseCampaignLowAvailabilityPicksTheTightestSchedule(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityLowAvailability}})

	// Room to spare: 100 minutes left, 10 needed, so 90 minutes of slack.
	relaxed := testCampaign("relaxed", "Relaxed Game", 100*time.Minute, 10, 0)
	// Tight: 30 minutes left, 20 needed, so 10 minutes of slack.
	tight := testCampaign("tight", "Tight Game", 30*time.Minute, 20, 0)

	campaign, _ := engine.chooseCampaign([]Campaign{relaxed, tight})

	if campaign == nil || campaign.ID != "tight" {
		t.Fatalf("campaign = %v, want the campaign with the least slack", campaign)
	}
}

// TestACampaignWithoutAChannelDoesNotTakeOver checks a campaign takes the
// miner over only when a tracked channel can play it now: a tighter deadline
// on a game nobody streams is no reason to abandon the minutes already
// watched. The pick still moves when nothing tracked works, because the
// directory walk finds a stream of its own.
func TestACampaignWithoutAChannelDoesNotTakeOver(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		// Only the top campaign's game has a live stream.
		if strings.Contains(string(body), "slug-top") {
			_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": [
				{"node": {
					"broadcaster": {"id": "9", "login": "top_channel", "displayName": "Top Channel"},
					"game": {"id": "", "name": "Top Game", "slug": "slug-top"},
					"viewersCount": 12
				}}
			]}}}}]`))

			return
		}

		_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": []}}}}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	held := testCampaign("held", "Held Game", 60*time.Minute, 80, 30)
	top := testCampaign("top", "Top Game", 10*time.Minute, 5, 0)

	// The only tracked channel plays the held campaign's game.
	heldChannel := Channel{ID: "1", Login: "held", Online: true, Viewers: 10, Game: held.Game}
	engine.channels = map[string]Channel{heldChannel.ID: heldChannel}
	engine.campaign = &held
	engine.ranked = []Campaign{top, held}

	campaign, _ := engine.chooseCampaign([]Campaign{top, held})
	if campaign == nil || campaign.ID != held.ID {
		t.Fatalf("campaign = %v, want the campaign a channel can still play", campaign)
	}

	// Nothing tracked earns either campaign any more, so the pick must not
	// stall: the directory walk still finds a stream.
	engine.channels = map[string]Channel{}

	channel, picked, _, err := engine.pickAnyChannel(context.Background(), client)
	if err != nil {
		t.Fatalf("pickAnyChannel() error = %v", err)
	}

	if channel == nil || picked == nil || picked.ID != top.ID {
		t.Fatalf("pick = %v on %v, want the campaign the directory can play", picked, channel)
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

	unlinked := testCampaign("unlinked", "Unlinked Game", 30*time.Minute, 20, 0)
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

	badge := testCampaign("badge", "Badge Game", 30*time.Minute, 20, 0)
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
			Drops:    []Drop{{ID: "drop-1", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour), RequiredMinutes: 30}},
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
	first := testCampaign("first", "First Game", 300*time.Minute, 20, 0)

	campaign, _ := engine.chooseCampaign([]Campaign{second, first})
	if campaign == nil || campaign.ID != "first" {
		t.Fatalf("campaign = %v, want the first game in the priority list", campaign)
	}
}

func TestLowAvailabilityHoldsTheCurrentCampaign(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityLowAvailability}})

	// 20 minutes of slack: 40 minutes left for 20 required minutes.
	held := testCampaign("held", "Held Game", 40*time.Minute, 20, 0)
	// 16 minutes of slack: tighter, but not by the margin the engine needs.
	challenger := testCampaign("challenger", "Challenger Game", 36*time.Minute, 20, 0)

	engine.campaign = &held

	campaign, _ := engine.chooseCampaign([]Campaign{challenger, held})
	if campaign == nil || campaign.ID != "held" {
		t.Fatalf("campaign = %v, want the campaign already being mined", campaign)
	}
}

func TestACampaignSwitchesOnlyWhenClearlyTighter(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityLowAvailability}})

	held := testCampaign("held", "Held Game", 40*time.Minute, 20, 0)
	// 5 minutes of slack, 15 fewer than the held campaign: worth the restart.
	challenger := testCampaign("challenger", "Challenger Game", 25*time.Minute, 20, 0)

	engine.campaign = &held
	engine.channels = map[string]Channel{
		"challenger": {ID: "challenger", Login: "challenger", Online: true, Game: challenger.Game},
	}

	campaign, _ := engine.chooseCampaign([]Campaign{held, challenger})
	if campaign == nil || campaign.ID != "challenger" {
		t.Fatalf("campaign = %v, want the clearly tighter one", campaign)
	}
}

// TestTheRankingPrefersTheRewardWithLessSlack guards the measure the ranking
// uses. As a ratio the 24-of-160 reward has 6.7 times the window it needs and the
// 114-of-580 one 5.1, so the ratio ranks the looser reward first. As minutes of
// grace they are 136 against 466, and the first is the reward at risk.
func TestTheRankingPrefersTheRewardWithLessSlack(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityLowAvailability}})

	nearlyDone := testCampaign("nearly-done", "Nearly Done Game", 160*time.Minute, 24, 0)
	loose := testCampaign("loose", "Loose Game", 580*time.Minute, 114, 0)

	ranked := engine.rankedCampaigns([]Campaign{loose, nearlyDone})
	if len(ranked) != 2 || ranked[0].ID != "nearly-done" {
		t.Fatalf("ranked = %v, want the reward with 136 minutes of slack first", ranked)
	}
}

// TestANearlyFinishedRewardIsNotAbandonedForALooseOne guards the hold against
// the live pair: 216 minutes into a 240-minute drop with 160 minutes of window
// left for the reward, against a campaign whose tightest drop has 466 minutes of
// grace. The hold keeps the reward the person is close to.
func TestANearlyFinishedRewardIsNotAbandonedForALooseOne(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityLowAvailability}})

	held := testCampaign("held", "Held Game", 160*time.Minute, 240, 216)
	challenger := testCampaign("challenger", "Challenger Game", 580*time.Minute, 114, 0)

	engine.campaign = &held
	engine.channels = map[string]Channel{
		"challenger": {ID: "challenger", Login: "challenger", Online: true, Game: challenger.Game},
	}

	campaign, _ := engine.chooseCampaign([]Campaign{held, challenger})
	if campaign == nil || campaign.ID != "held" {
		t.Fatalf("campaign = %v, want the nearly finished reward", campaign)
	}
}

// TestTheHoldGivesWayWhenTheOtherRewardIsNearlyDue guards the margin the other
// way: a challenger with 20 minutes of slack is 116 minutes tighter than the
// held reward, so the minutes watched on the held one are not worth the reward
// about to be lost.
func TestTheHoldGivesWayWhenTheOtherRewardIsNearlyDue(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityLowAvailability}})

	held := testCampaign("held", "Held Game", 160*time.Minute, 24, 0)
	nearlyDue := testCampaign("nearly-due", "Nearly Due Game", 100*time.Minute, 80, 0)

	engine.campaign = &held
	engine.channels = map[string]Channel{
		"nearly-due": {ID: "nearly-due", Login: "nearly-due", Online: true, Game: nearlyDue.Game},
	}

	campaign, _ := engine.chooseCampaign([]Campaign{held, nearlyDue})
	if campaign == nil || campaign.ID != "nearly-due" {
		t.Fatalf("campaign = %v, want the reward that is nearly due", campaign)
	}
}

// TestSlackCountsTheChainTheDropWaitsOn guards the unit of the measure: a drop's
// slack is its window less its whole chain, so a drop whose precondition eats the
// window has no slack even when its own minutes fit.
func TestSlackCountsTheChainTheDropWaitsOn(t *testing.T) {
	t.Parallel()

	now := time.Now()

	first := Drop{
		ID:              "first",
		Name:            "First drop",
		StartsAt:        now.Add(-time.Hour),
		EndsAt:          now.Add(2 * time.Hour),
		RequiredMinutes: 150,
	}
	second := Drop{
		ID:              "second",
		Name:            "Second drop",
		StartsAt:        now.Add(-time.Hour),
		EndsAt:          now.Add(4 * time.Hour),
		RequiredMinutes: 20,
		PreconditionIDs: []string{first.ID},
	}

	campaign := Campaign{
		ID:       "chained",
		Name:     "Chained",
		Game:     Game{Name: "Chained Game", Slug: "chained-game"},
		Status:   "ACTIVE",
		Linked:   true,
		StartsAt: now.Add(-time.Hour),
		EndsAt:   now.Add(4 * time.Hour),
		Drops:    []Drop{first, second},
	}

	// The chain is 170 minutes inside the second drop's four-hour window, so the
	// second drop alone would look 70 minutes loose.
	if slack := campaign.slack(now, second); slack != 70*time.Minute {
		t.Fatalf("slack of the second drop = %s, want 70m", slack)
	}

	if slack := campaign.slack(now, first); slack >= 0 {
		t.Fatalf("slack of the first drop = %s, want a lost link", slack)
	}

	if campaign.finishable(now, second) {
		t.Fatal("a drop whose chain has no slack is finishable")
	}

	if tightest, ok := campaign.tightestSlack(now); !ok || tightest >= 0 {
		t.Fatalf("tightestSlack = %s, want the lost link", tightest)
	}

	if _, ok := campaign.EarnableDrop(now); ok {
		t.Fatal("a drop whose chain has no slack was earned")
	}
}

func TestThePriorityListStillPreemptsTheHeldCampaign(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{
		PriorityMode: PriorityEndingSoonest,
		Priority:     []string{"Preferred Game"},
	}})

	held := testCampaign("held", "Held Game", 30*time.Minute, 20, 0)
	preferred := testCampaign("preferred", "Preferred Game", 120*time.Minute, 20, 0)

	engine.campaign = &held
	engine.channels = map[string]Channel{
		"preferred": {ID: "preferred", Login: "preferred", Online: true, Game: preferred.Game},
	}

	campaign, _ := engine.chooseCampaign([]Campaign{held, preferred})
	if campaign == nil || campaign.ID != "preferred" {
		t.Fatalf("campaign = %v, want the priority game to take over", campaign)
	}
}

func TestAnEarlierDeadlineStillTakesOver(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	held := testCampaign("held", "Held Game", 120*time.Minute, 20, 0)

	// The same deadline must not move the miner; the ID tie-break would put
	// "equal" first.
	equal := testCampaign("equal", "Equal Game", 120*time.Minute, 20, 0)
	equal.EndsAt = held.EndsAt

	for index := range equal.Drops {
		equal.Drops[index].EndsAt = held.EndsAt
	}

	engine.campaign = &held

	campaign, _ := engine.chooseCampaign([]Campaign{equal, held})
	if campaign == nil || campaign.ID != "held" {
		t.Fatalf("campaign = %v, want the equal deadline to hold the campaign", campaign)
	}

	sooner := testCampaign("sooner", "Sooner Game", 30*time.Minute, 20, 0)

	// The takeover needs a channel that can play the sooner campaign now.
	engine.channels = map[string]Channel{
		"sooner": {ID: "sooner", Login: "sooner", Online: true, Game: sooner.Game},
	}

	campaign, _ = engine.chooseCampaign([]Campaign{held, sooner})
	if campaign == nil || campaign.ID != "sooner" {
		t.Fatalf("campaign = %v, want the campaign with the earlier deadline", campaign)
	}
}

func TestAManualPickHoldsAgainstTheRanking(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	manual := testCampaign("manual", "Manual Game", 300*time.Minute, 20, 0)
	sooner := testCampaign("sooner", "Sooner Game", 30*time.Minute, 20, 0)

	engine.campaign = &manual
	engine.manualCampaign = manual.ID

	campaign, _ := engine.chooseCampaign([]Campaign{manual, sooner})
	if campaign == nil || campaign.ID != "manual" {
		t.Fatalf("campaign = %v, want the manual pick to hold", campaign)
	}

	// Once its drop is claimed, the pick no longer holds.
	finished := manual
	finished.Drops = append([]Drop(nil), manual.Drops...)
	finished.Drops[0].Claimed = true

	engine.campaign = &finished

	campaign, _ = engine.chooseCampaign([]Campaign{finished, sooner})
	if campaign == nil || campaign.ID != "sooner" {
		t.Fatalf("campaign = %v, want the ranking once the manual pick cannot earn", campaign)
	}
}

func TestTheRankingIsDeterministicWhenCampaignsTie(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	endsAt := time.Now().Add(30 * time.Minute)

	build := func(id string) Campaign {
		campaign := testCampaign(id, "Game "+id, 30*time.Minute, 20, 0)
		campaign.EndsAt = endsAt

		for index := range campaign.Drops {
			campaign.Drops[index].EndsAt = endsAt
		}

		return campaign
	}

	alpha := build("alpha")
	beta := build("beta")

	ranked := engine.rankedCampaigns([]Campaign{beta, alpha})
	if len(ranked) != 2 || ranked[0].ID != "alpha" || ranked[1].ID != "beta" {
		t.Fatalf("ranked = %v, want the ID tie-break to order alpha then beta", ranked)
	}
}

// TestTheRankingReadsEachDropDeadline guards the schedule a drop is on. Twitch
// closes a drop's own window, and a campaign can outlast it by days: read from
// the campaign's end, a drop that closes in half an hour looked ten days loose,
// so the miner kept working on another campaign and came back to find it gone.
func TestTheRankingReadsEachDropDeadline(t *testing.T) {
	t.Parallel()

	now := time.Now()

	weekly := Campaign{
		ID:       "weekly",
		Name:     "Weekly",
		Game:     Game{Name: "Weekly Game", Slug: "weekly"},
		Status:   "ACTIVE",
		Linked:   true,
		StartsAt: now.Add(-time.Hour),
		EndsAt:   now.Add(240 * time.Hour),
		Drops: []Drop{{
			ID:              "weekly-drop",
			Name:            "Drop",
			StartsAt:        now.Add(-time.Hour),
			EndsAt:          now.Add(30 * time.Minute),
			RequiredMinutes: 20,
		}},
	}

	// The campaign's own schedule: two hours left for sixty minutes, so 2.0.
	// The weekly campaign's drop: half an hour for twenty minutes, so 1.5.
	soon := testCampaign("soon", "Soon Game", 2*time.Hour, 60, 0)

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityLowAvailability}})

	campaign, _ := engine.chooseCampaign([]Campaign{soon, weekly})

	if campaign == nil || campaign.ID != "weekly" {
		t.Fatalf("campaign = %v, want the campaign whose drop closes in half an hour", campaign)
	}
}

// TestTheRankingReadsTheDropWithTheMostMinutes guards the minutes a campaign is
// measured by. Taking the drop closest to done divided the time left by ten
// minutes for a campaign that still needed ten hours, so it ranked as the
// loosest schedule in the inventory.
func TestTheRankingReadsTheDropWithTheMostMinutes(t *testing.T) {
	t.Parallel()

	now := time.Now()

	many := Campaign{
		ID:       "many",
		Name:     "Many",
		Game:     Game{Name: "Many Game", Slug: "many"},
		Status:   "ACTIVE",
		Linked:   true,
		StartsAt: now.Add(-time.Hour),
		EndsAt:   now.Add(2 * time.Hour),
		Drops: []Drop{
			{ID: "many-1", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(2 * time.Hour), RequiredMinutes: 10},
			{ID: "many-2", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(2 * time.Hour), RequiredMinutes: 600},
		},
	}

	// One drop, sixty minutes, two hours: 2.0. The campaign above needs six
	// hundred minutes in the same time, so 0.2.
	single := testCampaign("single", "Single Game", 2*time.Hour, 60, 0)

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityLowAvailability}})

	campaign, _ := engine.chooseCampaign([]Campaign{single, many})

	if campaign == nil || campaign.ID != "many" {
		t.Fatalf("campaign = %v, want the campaign that needs ten hours", campaign)
	}
}

// TestThePriorityOnlyScopeKeepsTheStrategy guards the two facts the scope and
// the strategy are. The scope filters the inventory to the priority list; the
// strategy still orders what the list leaves tied, which is every campaign of
// one game. With the scope standing in for the mode, a person who turned it on
// kept the interface's default and lost the strategy they had picked.
func TestThePriorityOnlyScopeKeepsTheStrategy(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{
		PriorityMode: PriorityLowAvailability,
		PriorityOnly: true,
		Priority:     []string{"Shared Game"},
	}})

	// The same game twice. The one that ends first is the loose one: 2 hours
	// for 10 minutes is 12.0. The other ends later and is tight: 4 hours for
	// 240 minutes is 1.0. A scope that stood in for the mode would order them by
	// the deadline and pick the loose one.
	relaxed := testCampaign("relaxed", "Shared Game", 2*time.Hour, 10, 0)
	tight := testCampaign("tight", "Shared Game", 4*time.Hour, 200, 0)

	campaign, _ := engine.chooseCampaign([]Campaign{relaxed, tight})

	if campaign == nil || campaign.ID != "tight" {
		t.Fatalf("campaign = %v, want the tightest schedule of the two campaigns of one game", campaign)
	}
}

// TestAnOlderPriorityOnlySettingsValueKeepsItsScope checks the read side of the
// value older versions stored: the scope it meant, and the strategy the
// interface showed beside it.
func TestAnOlderPriorityOnlySettingsValueKeepsItsScope(t *testing.T) {
	t.Parallel()

	settings := Settings{PriorityMode: LegacyPriorityOnly, Priority: []string{"Overwatch"}}.Normalize()

	if !settings.PriorityOnly {
		t.Fatalf("settings.PriorityOnly = false, want the scope the stored value meant")
	}

	if settings.PriorityMode != PriorityLowAvailability {
		t.Fatalf("settings.PriorityMode = %q, want %q", settings.PriorityMode, PriorityLowAvailability)
	}
}
