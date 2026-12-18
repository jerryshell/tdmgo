package miner

import (
	"encoding/json"
	"sort"
	"strconv"
	"testing"
	"time"
)

// TestTheQueueIsTheRankedListCapped checks the queue the dashboard draws: the
// ranking's own order, at most queuePreview entries, the full count beside it,
// and the flags that say which campaign is being mined and which one a person
// picked. The order is the ranking's and is never worked out a second time.
func TestTheQueueIsTheRankedListCapped(t *testing.T) {
	t.Parallel()

	now := time.Now()
	engine := NewEngine(EngineOptions{})

	ranked := make([]Campaign, 0, queuePreview+2)
	for index := 0; index < queuePreview+2; index++ {
		ranked = append(ranked, Campaign{
			ID:     "campaign-" + strconv.Itoa(index),
			Name:   "Campaign " + strconv.Itoa(index),
			Game:   Game{Name: "Game " + strconv.Itoa(index), Slug: "game-" + strconv.Itoa(index)},
			EndsAt: now.Add(time.Duration(index+1) * time.Hour),
			Drops: []Drop{{
				ID:              "drop",
				EndsAt:          now.Add(time.Hour),
				RequiredMinutes: 30,
				CurrentMinutes:  10,
			}},
		})
	}

	engine.ranked = ranked
	engine.campaign = &engine.ranked[1]
	engine.manualCampaign = ranked[1].ID
	engine.lastRefresh = now
	engine.settings.Priority = []string{"Game 1"}

	snapshot := engine.StatusSnapshot()

	if snapshot.QueueTotal != len(ranked) {
		t.Fatalf("queue total = %d, want %d", snapshot.QueueTotal, len(ranked))
	}

	if len(snapshot.Queue) != queuePreview {
		t.Fatalf("queue length = %d, want the preview cap of %d", len(snapshot.Queue), queuePreview)
	}

	for index, entry := range snapshot.Queue {
		want := ranked[index]

		if entry.ID != want.ID || entry.Name != want.Name || entry.Game != want.Game.Name || entry.GameSlug != want.Game.Slug {
			t.Fatalf("queue[%d] = %+v, want the ranked campaign %s", index, entry, want.ID)
		}

		if entry.RemainingMinutes != want.RemainingMinutes() {
			t.Fatalf("queue[%d] remaining = %d, want %d", index, entry.RemainingMinutes, want.RemainingMinutes())
		}

		if !entry.EndsAt.Equal(want.EndsAt) {
			t.Fatalf("queue[%d] ends at %v, want %v", index, entry.EndsAt, want.EndsAt)
		}

		if entry.Mining != (index == 1) {
			t.Fatalf("queue[%d] mining = %v, want %v", index, entry.Mining, index == 1)
		}

		if entry.Manual != (index == 1) {
			t.Fatalf("queue[%d] manual = %v, want %v", index, entry.Manual, index == 1)
		}

		// 60 minutes of window less the 20 minutes the drop still needs.
		if entry.SlackMinutes == nil || *entry.SlackMinutes != 40 {
			t.Fatalf("queue[%d] slack = %v, want 40", index, entry.SlackMinutes)
		}

		wantRank := 0
		if index == 1 {
			wantRank = 1
		}

		if entry.PriorityRank != wantRank {
			t.Fatalf("queue[%d] priority rank = %d, want %d", index, entry.PriorityRank, wantRank)
		}
	}
}

// TestTheQueueSnapshotSharesNoSlice checks the promise Snapshot makes: writing
// into a queue hands the caller a value and not a window on the engine. Each
// poll builds its own entries, so one reader cannot change the next one.
func TestTheQueueSnapshotSharesNoSlice(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	engine.ranked = []Campaign{{
		ID:   "campaign-1",
		Name: "Campaign",
		Game: Game{Name: "Game"},
		Drops: []Drop{{
			ID:              "drop",
			RequiredMinutes: 30,
			CurrentMinutes:  10,
		}},
	}}

	first := engine.StatusSnapshot()
	first.Queue[0].Name = "changed"

	if got := engine.ranked[0].Name; got != "Campaign" {
		t.Fatalf("engine campaign = %q after the snapshot was written, want Campaign", got)
	}

	if got := engine.StatusSnapshot().Queue[0].Name; got != "Campaign" {
		t.Fatalf("next snapshot = %q after the first was written, want Campaign", got)
	}
}

// TestAnUnrefreshedEngineHasAnEmptyQueue checks what a reader sees before the
// first refresh, on a signed-out account or with nothing to earn: an empty
// queue, and a JSON array rather than a missing or null field.
func TestAnUnrefreshedEngineHasAnEmptyQueue(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})

	snapshot := engine.StatusSnapshot()

	if snapshot.Queue == nil || len(snapshot.Queue) != 0 {
		t.Fatalf("queue = %#v, want an empty slice", snapshot.Queue)
	}

	if snapshot.QueueTotal != 0 {
		t.Fatalf("queue total = %d, want 0", snapshot.QueueTotal)
	}

	encoded, err := json.Marshal(snapshot.Queue)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	if string(encoded) != "[]" {
		t.Fatalf("queue JSON = %s, want []", encoded)
	}
}

// TestTheQueueEntrySendsOnlyWhatARowDraws checks the fields the status poll
// carries for one row. A campaign's drops and allow list are hundreds of fields
// over a hundred rows, and the queue rides every five-second poll.
func TestTheQueueEntrySendsOnlyWhatARowDraws(t *testing.T) {
	t.Parallel()

	encoded, err := json.Marshal(QueueEntry{
		ID:               "campaign-1",
		Name:             "Campaign",
		Game:             "Game",
		GameSlug:         "game",
		EndsAt:           time.Now(),
		RemainingMinutes: 20,
		SlackMinutes:     new(int),
		PriorityRank:     2,
		Mining:           true,
		Manual:           true,
	})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	got := make([]string, 0, len(fields))
	for key := range fields {
		got = append(got, key)
	}

	sort.Strings(got)

	want := []string{"ends_at", "game", "game_slug", "id", "manual", "mining", "name", "priority_rank", "remaining_minutes", "slack_minutes"}
	if len(got) != len(want) {
		t.Fatalf("queue entry fields = %v, want %v", got, want)
	}

	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("queue entry fields = %v, want %v", got, want)
		}
	}
}

// TestGameSlugsMapEachGameForItsLink checks that a game named only by a
// stored claim still finds its slug, matched without regard to case or space.
func TestGameSlugsMapEachGameForItsLink(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	engine.campaigns = []Campaign{
		{Game: Game{Name: "Fortnite", Slug: "fortnite"}},
		{Game: Game{Name: "  Counter-Strike 2 ", Slug: "counter-strike-2"}},
		{Game: Game{Name: "No Slug", Slug: ""}},
	}

	slugs := engine.GameSlugs()

	if slugs["fortnite"] != "fortnite" {
		t.Fatalf("Fortnite slug = %q, want fortnite", slugs["fortnite"])
	}

	if slugs["counter-strike 2"] != "counter-strike-2" {
		t.Fatalf("Counter-Strike 2 slug = %q, want counter-strike-2", slugs["counter-strike 2"])
	}

	if _, ok := slugs["no slug"]; ok {
		t.Fatalf("a game without a slug was added to the map: %+v", slugs)
	}
}

// TestTheQueueCarriesEachCampaignsSlackAndPriorityRank checks the two measures
// the page reads: the tightest slack of the campaign as of the last refresh,
// negative when a drop is already short, absent when nothing is left to earn;
// and the game's place in the priority list, absent when the list does not name
// it.
func TestTheQueueCarriesEachCampaignsSlackAndPriorityRank(t *testing.T) {
	t.Parallel()

	now := time.Now()
	engine := NewEngine(EngineOptions{Settings: Settings{
		Priority: []string{"First Game", "Second Game"},
	}})
	engine.lastRefresh = now

	// One drop has 100 minutes to spare and another is 20 minutes short, so the
	// campaign's tightest slack is the short one.
	listed := Campaign{
		ID:   "listed",
		Name: "Listed",
		Game: Game{Name: "First Game"},
		Drops: []Drop{
			{ID: "loose", EndsAt: now.Add(2 * time.Hour), RequiredMinutes: 20},
			{ID: "lost", EndsAt: now.Add(10 * time.Minute), RequiredMinutes: 30},
		},
	}
	second := Campaign{
		ID:   "second",
		Name: "Second",
		Game: Game{Name: "Second Game"},
		Drops: []Drop{{
			ID:              "drop",
			EndsAt:          now.Add(50 * time.Minute),
			RequiredMinutes: 40,
			CurrentMinutes:  15,
		}},
	}
	finished := Campaign{
		ID:   "finished",
		Name: "Finished",
		Game: Game{Name: "Other Game"},
		Drops: []Drop{{
			ID:              "done",
			EndsAt:          now.Add(time.Hour),
			RequiredMinutes: 10,
			Claimed:         true,
		}},
	}

	engine.ranked = []Campaign{listed, second, finished}

	queue := engine.StatusSnapshot().Queue
	if len(queue) != 3 {
		t.Fatalf("queue length = %d, want 3", len(queue))
	}

	if queue[0].SlackMinutes == nil || *queue[0].SlackMinutes != -20 {
		t.Fatalf("listed slack = %v, want -20", queue[0].SlackMinutes)
	}

	if queue[0].PriorityRank != 1 {
		t.Fatalf("listed priority rank = %d, want 1", queue[0].PriorityRank)
	}

	// A 50-minute window less the 25 minutes still needed.
	if queue[1].SlackMinutes == nil || *queue[1].SlackMinutes != 25 {
		t.Fatalf("second slack = %v, want 25", queue[1].SlackMinutes)
	}

	if queue[1].PriorityRank != 2 {
		t.Fatalf("second priority rank = %d, want 2", queue[1].PriorityRank)
	}

	if queue[2].SlackMinutes != nil {
		t.Fatalf("finished slack = %d, want null", *queue[2].SlackMinutes)
	}

	if queue[2].PriorityRank != 0 {
		t.Fatalf("unlisted priority rank = %d, want 0", queue[2].PriorityRank)
	}
}

// TestTheHoldReasonIsNamed checks the four reasons
// a pick can keep a campaign below the ranking's first, and that a takeover
// carries no reason. The page prints one line from this value, so a wrong
// reason is a false explanation on the dashboard.
func TestTheHoldReasonIsNamed(t *testing.T) {
	t.Parallel()

	t.Run("manual pick", func(t *testing.T) {
		t.Parallel()

		engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})
		manual := testCampaign("manual", "Manual Game", 300*time.Minute, 20, 0)
		sooner := testCampaign("sooner", "Sooner Game", 30*time.Minute, 20, 0)
		engine.campaign = &manual
		engine.manualCampaign = manual.ID

		campaign, _, reason := engine.pickCampaign([]Campaign{manual, sooner})
		if campaign == nil || campaign.ID != manual.ID {
			t.Fatalf("campaign = %v, want the manual pick", campaign)
		}

		if reason != HoldManual {
			t.Fatalf("reason = %q, want %q", reason, HoldManual)
		}
	})

	t.Run("no live channel", func(t *testing.T) {
		t.Parallel()

		engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})
		held := testCampaign("held", "Held Game", 120*time.Minute, 20, 0)
		challenger := testCampaign("challenger", "Challenger Game", 30*time.Minute, 20, 0)
		engine.campaign = &held
		// The only tracked channel plays the held campaign's game.
		engine.channels = map[string]Channel{
			"held": {ID: "held", Login: "held", Online: true, Game: held.Game},
		}

		campaign, _, reason := engine.pickCampaign([]Campaign{held, challenger})
		if campaign == nil || campaign.ID != held.ID {
			t.Fatalf("campaign = %v, want the campaign a channel can play", campaign)
		}

		if reason != HoldNoChannel {
			t.Fatalf("reason = %q, want %q", reason, HoldNoChannel)
		}
	})

	t.Run("slack margin too small", func(t *testing.T) {
		t.Parallel()

		engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityLowAvailability}})
		// 20 minutes of slack against 16: tighter, but not by the margin.
		held := testCampaign("held", "Held Game", 40*time.Minute, 20, 0)
		challenger := testCampaign("challenger", "Challenger Game", 36*time.Minute, 20, 0)
		engine.campaign = &held
		// The challenger is watchable, so the pick reaches the margin check.
		engine.channels = map[string]Channel{
			"challenger": {ID: "challenger", Login: "challenger", Online: true, Game: challenger.Game},
		}

		campaign, _, reason := engine.pickCampaign([]Campaign{challenger, held})
		if campaign == nil || campaign.ID != held.ID {
			t.Fatalf("campaign = %v, want the held campaign", campaign)
		}

		if reason != HoldSlack {
			t.Fatalf("reason = %q, want %q", reason, HoldSlack)
		}
	})

	t.Run("deadline not earlier", func(t *testing.T) {
		t.Parallel()

		engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})
		held := testCampaign("held", "Held Game", 120*time.Minute, 20, 0)

		// The same deadline and a smaller ID put equal before held in the
		// ranking, yet it is no reason to switch.
		equal := testCampaign("equal", "Equal Game", 120*time.Minute, 20, 0)
		equal.EndsAt = held.EndsAt
		for index := range equal.Drops {
			equal.Drops[index].EndsAt = held.EndsAt
		}

		engine.campaign = &held
		engine.channels = map[string]Channel{
			"equal": {ID: "equal", Login: "equal", Online: true, Game: equal.Game},
		}

		campaign, _, reason := engine.pickCampaign([]Campaign{equal, held})
		if campaign == nil || campaign.ID != held.ID {
			t.Fatalf("campaign = %v, want the held campaign", campaign)
		}

		if reason != HoldDeadline {
			t.Fatalf("reason = %q, want %q", reason, HoldDeadline)
		}
	})

	t.Run("takeover", func(t *testing.T) {
		t.Parallel()

		engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})
		held := testCampaign("held", "Held Game", 120*time.Minute, 20, 0)
		sooner := testCampaign("sooner", "Sooner Game", 30*time.Minute, 20, 0)
		engine.campaign = &held
		engine.channels = map[string]Channel{
			"sooner": {ID: "sooner", Login: "sooner", Online: true, Game: sooner.Game},
		}

		campaign, _, reason := engine.pickCampaign([]Campaign{held, sooner})
		if campaign == nil || campaign.ID != sooner.ID {
			t.Fatalf("campaign = %v, want the sooner campaign to take over", campaign)
		}

		if reason != "" {
			t.Fatalf("reason = %q, want no reason when the ranking's first is mined", reason)
		}
	})
}

// TestTheSnapshotCarriesTheHoldReason checks that the reason the last pick left
// travels with the status call, and that a fresh engine explains nothing.
func TestTheSnapshotCarriesTheHoldReason(t *testing.T) {
	t.Parallel()

	if reason := NewEngine(EngineOptions{}).StatusSnapshot().HoldReason; reason != "" {
		t.Fatalf("reason = %q before a pick, want empty", reason)
	}

	engine := NewEngine(EngineOptions{})
	top := testCampaign("top", "Top Game", 30*time.Minute, 20, 0)
	held := testCampaign("held", "Held Game", 120*time.Minute, 20, 0)
	engine.ranked = []Campaign{top, held}
	engine.campaign = &held
	engine.holdReason = HoldSlack

	snapshot := engine.StatusSnapshot()
	if snapshot.HoldReason != HoldSlack {
		t.Fatalf("snapshot reason = %q, want %q", snapshot.HoldReason, HoldSlack)
	}

	if len(snapshot.Queue) != 2 || snapshot.Queue[1].Mining != true {
		t.Fatalf("queue = %+v, want the held campaign marked as mined", snapshot.Queue)
	}
}

// TestAChannelSwitchKeepsOrReplacesTheHoldReason checks the three ways a
// channel pick meets the reason: the same campaign keeps the reason its pick
// gave, the ranking's first leaves nothing to explain, and any other campaign
// was reached because the first had no channel to watch.
func TestAChannelSwitchKeepsOrReplacesTheHoldReason(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})
	top := testCampaign("top", "Top Game", 30*time.Minute, 20, 0)
	held := testCampaign("held", "Held Game", 120*time.Minute, 20, 0)
	other := testCampaign("other", "Other Game", 180*time.Minute, 20, 0)
	engine.ranked = []Campaign{top, held, other}
	engine.campaign = &held
	engine.holdReason = HoldSlack

	drop, _ := held.EarnableDrop(time.Now())

	engine.switchChannel(Channel{ID: "held", Login: "held", Online: true, Game: held.Game}, held, &drop)
	if engine.holdReason != HoldSlack {
		t.Fatalf("same campaign reason = %q, want %q", engine.holdReason, HoldSlack)
	}

	engine.switchChannel(Channel{ID: "top", Login: "top", Online: true, Game: top.Game}, top, &drop)
	if engine.holdReason != "" {
		t.Fatalf("top campaign reason = %q, want empty", engine.holdReason)
	}

	engine.switchChannel(Channel{ID: "other", Login: "other", Online: true, Game: other.Game}, other, &drop)
	if engine.holdReason != HoldNoChannel {
		t.Fatalf("lower campaign reason = %q, want %q", engine.holdReason, HoldNoChannel)
	}
}

// TestAManualChannelSwitchNamesTheHoldReason checks that a channel switch sets a
// manual pick and explains it only when the pick is not the ranking's first.
func TestAManualChannelSwitchNamesTheHoldReason(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})
	top := testCampaign("top", "Top Game", 30*time.Minute, 20, 0)
	held := testCampaign("held", "Held Game", 120*time.Minute, 20, 0)
	engine.ranked = []Campaign{top, held}
	engine.channels = map[string]Channel{
		"held": {ID: "held", Login: "held", DisplayName: "Held", Online: true, Game: held.Game},
		"top":  {ID: "top", Login: "top", DisplayName: "Top", Online: true, Game: top.Game},
	}

	if err := engine.WatchChannel("held"); err != nil {
		t.Fatalf("WatchChannel() error = %v", err)
	}

	if engine.holdReason != HoldManual {
		t.Fatalf("held pick reason = %q, want %q", engine.holdReason, HoldManual)
	}

	if err := engine.WatchChannel("top"); err != nil {
		t.Fatalf("WatchChannel() error = %v", err)
	}

	if engine.holdReason != "" {
		t.Fatalf("top pick reason = %q, want empty", engine.holdReason)
	}
}
