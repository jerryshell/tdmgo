package miner

import (
	"strings"
	"testing"
	"time"
)

// TestADropThatCannotFinishIsNeverMined describes the campaign a person watches
// on the dashboard: a drop that needs 178 minutes inside a window of 85. It ranks
// first under low_availability and pays nothing, so the miner must skip it and
// work on a campaign it can claim.
func TestADropThatCannotFinishIsNeverMined(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	now := time.Now()

	impossible := testCampaign("impossible", "Impossible Game", 85*time.Minute, 178, 0)
	feasible := testCampaign("feasible", "Feasible Game", 300*time.Minute, 60, 0)

	if impossible.Finishable(now) {
		t.Fatal("a drop that needs more minutes than its window has left is finishable")
	}

	if impossible.CanEarn(now) {
		t.Fatal("a campaign that cannot finish can still be earned")
	}

	for _, campaign := range engine.rankedCampaigns([]Campaign{impossible, feasible}) {
		if campaign.ID == impossible.ID {
			t.Fatal("the ranking kept a campaign that cannot finish")
		}
	}

	campaign, _ := engine.chooseCampaign([]Campaign{impossible, feasible})
	if campaign == nil || campaign.ID != feasible.ID {
		t.Fatalf("campaign = %v, want the campaign that can finish", campaign)
	}

	// The control: the same fixture with the minutes the window holds is mined.
	reachable := testCampaign("reachable", "Reachable Game", 85*time.Minute, 60, 0)
	if !reachable.Finishable(now) || !reachable.CanEarn(now) {
		t.Fatal("a drop that fits its window must stay earnable")
	}
}

// TestAHeldCampaignThatCannotFinishIsReleased checks the hold in chooseCampaign:
// once the campaign being mined can no longer finish, the miner moves to a
// campaign it can claim instead of spending what is left on a reward that cannot
// arrive.
func TestAHeldCampaignThatCannotFinishIsReleased(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})

	impossible := testCampaign("impossible", "Impossible Game", 85*time.Minute, 178, 30)
	feasible := testCampaign("feasible", "Feasible Game", 300*time.Minute, 60, 0)

	held := impossible
	engine.campaign = &held

	// A channel is tracked for the held campaign's game only, so a takeover that
	// only argued about the deadline would stay where it is.
	channel := Channel{ID: "1", Login: "held", Online: true, Viewers: 10, Game: held.Game}
	engine.channels = map[string]Channel{channel.ID: channel}
	engine.ranked = []Campaign{impossible, feasible}

	campaign, drop := engine.chooseCampaign([]Campaign{impossible, feasible})
	if campaign == nil || drop == nil {
		t.Fatalf("campaign = %v, drop = %v, want the campaign that can finish", campaign, drop)
	}

	if campaign.ID != feasible.ID {
		t.Fatalf("campaign = %q, want the feasible one once the held one cannot finish", campaign.ID)
	}
}

// TestAChainedDropWhosePreconditionCannotFinishIsSkipped checks the second link
// of the rule: Twitch closes each drop's own window, so a drop whose whole chain
// fits before its own window ends is still lost when a drop it waits behind
// cannot finish.
func TestAChainedDropWhosePreconditionCannotFinishIsSkipped(t *testing.T) {
	t.Parallel()

	now := time.Now()

	first := Drop{
		ID:              "first",
		Name:            "First drop",
		StartsAt:        now.Add(-time.Hour),
		EndsAt:          now.Add(2 * time.Hour),
		RequiredMinutes: 200,
	}
	second := Drop{
		ID:              "second",
		Name:            "Second drop",
		StartsAt:        now.Add(-time.Hour),
		EndsAt:          now.Add(4 * time.Hour),
		RequiredMinutes: 10,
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

	// The second drop's own sum fits before its own window ends, so only the
	// link it waits behind can rule it out.
	if needed := time.Duration(campaign.totalRemaining(second)) * time.Minute; needed > second.EndsAt.Sub(now) {
		t.Fatalf("the chain needs %s and the drop has %s left: the fixture tests nothing", needed, second.EndsAt.Sub(now))
	}

	if campaign.finishable(now, second) {
		t.Fatal("a drop whose precondition cannot finish is finishable")
	}

	if campaign.Finishable(now) {
		t.Fatal("a campaign whose chain cannot finish is finishable")
	}

	if _, ok := campaign.EarnableDrop(now); ok {
		t.Fatal("a drop behind a precondition that cannot finish was earned")
	}
}

// TestAManualPickThatCannotFinishReturnsToTheRanking checks that a person's pick
// does not hold the miner on a campaign that cannot pay out: the pick is dropped
// and the ranking decides again.
func TestAManualPickThatCannotFinishReturnsToTheRanking(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})

	impossible := testCampaign("impossible", "Impossible Game", 85*time.Minute, 178, 0)
	feasible := testCampaign("feasible", "Feasible Game", 300*time.Minute, 60, 0)

	engine.manualCampaign = impossible.ID
	engine.ranked = []Campaign{impossible, feasible}

	campaign, _ := engine.chooseCampaign([]Campaign{impossible, feasible})
	if campaign == nil || campaign.ID != feasible.ID {
		t.Fatalf("campaign = %v, want the ranking's campaign instead of the pick", campaign)
	}

	if _, _, ok := engine.manualSelectionLocked(engine.ranked, time.Now()); ok {
		t.Fatal("the pick survived, so it still outranks the ranking")
	}

	if engine.manualCampaign != "" {
		t.Fatalf("manual campaign = %q, want the pick dropped", engine.manualCampaign)
	}
}

// TestACampaignThatCannotFinishIsNamedInAWarning guards the line a person needs
// to read why the miner left a campaign it was working on. A refresh runs every
// minute, so the line is written once per campaign and names the numbers.
func TestACampaignThatCannotFinishIsNamedInAWarning(t *testing.T) {
	t.Parallel()

	now := time.Now()

	campaign := Campaign{
		ID:       "impossible",
		Name:     "Impossible Campaign",
		Game:     Game{Name: "Impossible Game", Slug: "impossible-game"},
		Status:   "ACTIVE",
		Linked:   true,
		StartsAt: now.Add(-time.Hour),
		EndsAt:   now.Add(85 * time.Minute),
		Drops: []Drop{{
			ID:              "impossible-drop",
			Name:            "Long drop",
			StartsAt:        now.Add(-time.Hour),
			EndsAt:          now.Add(85 * time.Minute),
			RequiredMinutes: 178,
		}},
	}

	warnings := func(engine *Engine, needle string) []string {
		var lines []string

		for _, line := range engine.log.Entries(0, 0) {
			if line.Level == LevelWarn && strings.Contains(line.Message, needle) {
				lines = append(lines, line.Message)
			}
		}

		return lines
	}

	engine := NewEngine(EngineOptions{})

	held := campaign
	engine.logUnfinishableCampaigns(&held, "", []Campaign{campaign}, now)

	lines := warnings(engine, "cannot finish")
	if len(lines) != 1 {
		t.Fatalf("warnings = %v, want one line", lines)
	}

	for _, want := range []string{"Impossible Campaign", "Impossible Game", "178", "85"} {
		if !strings.Contains(lines[0], want) {
			t.Fatalf("warning = %q, want it to name %q", lines[0], want)
		}
	}

	// A refresh a minute later writes nothing: the campaign is already named.
	engine.logUnfinishableCampaigns(&held, "", []Campaign{campaign}, now)

	if lines := warnings(engine, "cannot finish"); len(lines) != 1 {
		t.Fatalf("warnings = %v, want the second refresh to stay quiet", lines)
	}

	// A campaign that can finish is not news.
	reachable := testCampaign("reachable", "Reachable Game", 85*time.Minute, 60, 0)
	engine.logUnfinishableCampaigns(&reachable, "", []Campaign{campaign, reachable}, now)

	if lines := warnings(engine, "Reachable"); len(lines) != 0 {
		t.Fatalf("warnings = %v, want none for a campaign that fits its window", lines)
	}

	// A person's pick that cannot finish has its own line.
	engine = NewEngine(EngineOptions{})
	engine.logUnfinishableCampaigns(nil, campaign.ID, []Campaign{campaign}, now)

	lines = warnings(engine, "manual pick")
	if len(lines) != 1 {
		t.Fatalf("warnings = %v, want one line naming the manual pick", lines)
	}

	if !strings.Contains(lines[0], "Impossible Campaign") {
		t.Fatalf("warning = %q, want it to name the campaign", lines[0])
	}
}
