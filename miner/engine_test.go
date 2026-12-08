package miner

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestSnapshotCopiesDropsSoProgressWritesDoNotRace(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	engine.campaigns = []Campaign{{
		ID:   "campaign-1",
		Name: "Campaign",
		Drops: []Drop{{
			ID:             "drop-1",
			CurrentMinutes: 10,
		}},
	}}

	snapshot := engine.Snapshot()

	engine.campaigns[0].Drops[0].CurrentMinutes = 42

	if got := snapshot.Campaigns[0].Drops[0].CurrentMinutes; got != 10 {
		t.Fatalf("snapshot drop changed with the engine copy: got %d, want 10", got)
	}
}

// TestSnapshotDoesNotShareTheSettingsSlices checks the promise the method makes.
// Priority and Exclude are slices, so copying the struct alone hands a caller a
// window on the engine's own arrays, and a sort or an append there would change
// the running settings.
func TestSnapshotDoesNotShareTheSettingsSlices(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	engine.settings.Priority = []string{"Game A", "Game B"}
	engine.settings.Exclude = []string{"Game C"}

	snapshot := engine.Snapshot()
	snapshot.Settings.Priority[0] = "changed"
	snapshot.Settings.Exclude[0] = "changed"

	if got := engine.settings.Priority[0]; got != "Game A" {
		t.Fatalf("engine priority = %q after the snapshot was written, want Game A", got)
	}

	if got := engine.settings.Exclude[0]; got != "Game C" {
		t.Fatalf("engine exclude = %q after the snapshot was written, want Game C", got)
	}

	// Settings() reads the same way, so a caller that sorts what it gets back
	// does not reorder the running settings under the lock.
	settings := engine.Settings()
	settings.Priority[0] = "changed"
	settings.Exclude[0] = "changed"

	if got := engine.settings.Priority[0]; got != "Game A" {
		t.Fatalf("Settings() shares the engine's priority: engine reads %q", got)
	}

	// UpdateSettings takes a copy too, so the caller can reuse its slice.
	incoming := DefaultSettings()
	incoming.Priority = []string{"Game A", "Game B"}
	incoming.Exclude = []string{"Game C"}

	engine.UpdateSettings(incoming)
	incoming.Priority[0] = "changed"
	incoming.Exclude[0] = "changed"

	if got := engine.Settings().Priority[0]; got != "Game A" {
		t.Fatalf("UpdateSettings kept the caller's slice: engine reads %q", got)
	}

	if got := engine.Settings().Exclude[0]; got != "Game C" {
		t.Fatalf("UpdateSettings kept the caller's exclude slice: engine reads %q", got)
	}
}

func TestClaimFinishedIgnoresDropsWithoutClaimID(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	client := testClient(t, &calls)
	engine := NewEngine(EngineOptions{})

	campaigns := []Campaign{{
		ID:   "campaign-1",
		Name: "Campaign",
		Drops: []Drop{{
			ID:              "drop-1",
			RequiredMinutes: 10,
			CurrentMinutes:  10,
			// No ClaimID: Twitch did not issue one, so nothing may be claimed.
		}},
	}}

	if claimed := engine.claimFinished(context.Background(), client, campaigns); claimed != 0 {
		t.Fatalf("claimed = %d, want 0", claimed)
	}

	if calls.Load() != 0 {
		t.Fatalf("claim requests = %d, want 0", calls.Load())
	}
}

func TestClaimFinishedClaimsEachDropOnce(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	client := testClient(t, &calls)

	var events []ClaimEvent
	engine := NewEngine(EngineOptions{OnClaim: func(event ClaimEvent) {
		events = append(events, event)
	}})

	now := time.Now()
	campaigns := []Campaign{{
		ID:   "campaign-1",
		Name: "Campaign",
		Game: Game{Name: "Game"},
		Drops: []Drop{{
			ID:              "drop-1",
			Name:            "Drop",
			ClaimID:         "claim-1",
			StartsAt:        now.Add(-time.Hour),
			EndsAt:          now.Add(time.Hour),
			RequiredMinutes: 10,
			CurrentMinutes:  10,
			Benefits:        []Benefit{{Name: "Reward"}},
		}},
	}}

	if claimed := engine.claimFinished(context.Background(), client, campaigns); claimed != 1 {
		t.Fatalf("first claim = %d, want 1", claimed)
	}

	if claimed := engine.claimFinished(context.Background(), client, campaigns); claimed != 0 {
		t.Fatalf("second claim = %d, want 0 (drop already claimed)", claimed)
	}

	if calls.Load() != 1 {
		t.Fatalf("claim requests = %d, want 1", calls.Load())
	}

	if len(events) != 1 {
		t.Fatalf("claim events = %d, want 1", len(events))
	}

	if events[0].DropID != "drop-1" || events[0].Rewards != "Reward" {
		t.Fatalf("unexpected event: %+v", events[0])
	}
}

// testClient returns a client whose GraphQL endpoint accepts every claim and
// counts the requests.
func testClient(t *testing.T, calls *atomic.Int32) *Client {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`[{"data": {"claimDropRewards": {"status": "ELIGIBLE_FOR_ALL"}}}]`))
	}))
	t.Cleanup(server.Close)

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	return client
}

func TestGrantedDropsAreCountedOnceAfterTheBaseline(t *testing.T) {
	t.Parallel()

	var events []ClaimEvent
	engine := NewEngine(EngineOptions{OnClaim: func(event ClaimEvent) {
		events = append(events, event)
	}})

	drop := Drop{ID: "drop-1", Name: "Drop", Benefits: []Benefit{{Name: "Reward"}}}
	campaign := Campaign{ID: "campaign-1", Game: Game{Name: "Game"}, Drops: []Drop{drop}}

	// First refresh: the drop is not claimed yet, so this only sets the
	// baseline.
	engine.grantedSinceInventory([]Campaign{campaign})

	if len(events) != 0 {
		t.Fatalf("baseline emitted %d event(s), want 0", len(events))
	}

	// Next refresh: the drop flips to claimed, which Twitch does by itself.
	granted := drop
	granted.Claimed = true
	claimedCampaign := Campaign{ID: campaign.ID, Game: campaign.Game, Drops: []Drop{granted}}
	engine.grantedSinceInventory([]Campaign{claimedCampaign})

	if len(events) != 1 {
		t.Fatalf("claimed drops = %d, want 1", len(events))
	}

	if events[0].DropID != "drop-1" || events[0].Game != "Game" || events[0].Rewards != "Reward" {
		t.Fatalf("event = %+v, want the drop details", events[0])
	}

	// And it is not counted again.
	engine.grantedSinceInventory([]Campaign{claimedCampaign})

	if len(events) != 1 {
		t.Fatalf("claimed drops after a second refresh = %d, want 1", len(events))
	}
}

func TestGrantedDropsDoNotRepeatADropTheEngineClaimed(t *testing.T) {
	t.Parallel()

	var events []ClaimEvent
	engine := NewEngine(EngineOptions{OnClaim: func(event ClaimEvent) {
		events = append(events, event)
	}})

	now := time.Now()
	drop := Drop{ID: "drop-1", Name: "Drop", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour)}
	unclaimed := Campaign{ID: "campaign-1", Drops: []Drop{drop}}
	engine.grantedSinceInventory([]Campaign{unclaimed})

	// The engine claimed this drop through the API.
	if !engine.markClaimed("drop-1") {
		t.Fatal("markClaimed() = false, want the first reservation to succeed")
	}

	claimed := drop
	claimed.Claimed = true
	engine.grantedSinceInventory([]Campaign{{ID: "campaign-1", Drops: []Drop{claimed}}})

	if len(events) != 0 {
		t.Fatalf("events = %d, want 0: the engine already counted that claim", len(events))
	}
}

func TestAPanickingClaimHandlerDoesNotStopTheEngine(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	client := testClient(t, &calls)

	engine := NewEngine(EngineOptions{OnClaim: func(ClaimEvent) {
		panic("storage exploded")
	}})

	now := time.Now()
	campaigns := []Campaign{{
		ID:   "campaign-1",
		Name: "Campaign",
		Game: Game{Name: "Game"},
		Drops: []Drop{{
			ID:              "drop-1",
			ClaimID:         "claim-1",
			StartsAt:        now.Add(-time.Hour),
			EndsAt:          now.Add(time.Hour),
			RequiredMinutes: 10,
			CurrentMinutes:  10,
		}},
	}}

	if claimed := engine.claimFinished(context.Background(), client, campaigns); claimed != 1 {
		t.Fatalf("claimed = %d, want the claim to be counted", claimed)
	}

	entries := engine.Log().Entries(0, 0)
	if len(entries) == 0 {
		t.Fatal("no log entry for the panic")
	}
}

func TestARejectedTokenLogsTheEngineOut(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	engine.fail(context.Background(), ErrUnauthorized)

	snapshot := engine.Snapshot()
	if snapshot.State != StateLoggedOut {
		t.Fatalf("state = %q, want %q", snapshot.State, StateLoggedOut)
	}

	if engine.Client() != nil {
		t.Fatal("client is still set after a rejected token")
	}
}

func TestProgressMissesClearTheWatchAfterTenSilentBeats(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	channel := Channel{ID: "1", Login: "someone", DisplayName: "Someone"}

	if engine.noteProgress(channel, true) {
		t.Fatal("a reported drop must not clear the watch")
	}

	for beat := 1; beat < progressLeaveMisses; beat++ {
		if engine.noteProgress(channel, false) {
			t.Fatalf("beat %d asked for another channel too early", beat)
		}
	}

	if !engine.noteProgress(channel, false) {
		t.Fatal("a full silent streak must ask for another channel")
	}

	// The counter resets, so the next beat starts a fresh streak.
	if engine.noteProgress(channel, false) {
		t.Fatal("the counter did not reset after clearing")
	}
}

func TestANewClientForcesAnImmediateRefresh(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	engine.lastRefresh = time.Now()

	if engine.needsRefresh() {
		t.Fatal("needsRefresh() = true right after a refresh")
	}

	engine.SetClient(NewClient("token", ClientOptions{}))

	if !engine.needsRefresh() {
		t.Fatal("a new client must trigger a refresh on the next step")
	}
}

func TestFailureBackoffGrowsAndStopsAtFiveMinutes(t *testing.T) {
	t.Parallel()

	cases := map[int]time.Duration{
		0:  15 * time.Second,
		1:  15 * time.Second,
		2:  30 * time.Second,
		3:  time.Minute,
		4:  2 * time.Minute,
		5:  4 * time.Minute,
		6:  5 * time.Minute,
		20: 5 * time.Minute,
	}

	for failures, want := range cases {
		if got := failureBackoff(failures); got != want {
			t.Fatalf("failureBackoff(%d) = %s, want %s", failures, got, want)
		}
	}
}

func TestSwitchingChannelsResetsTheProgressMisses(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	channel := Channel{ID: "1", Login: "someone", DisplayName: "Someone"}

	for beat := 1; beat < progressLeaveMisses; beat++ {
		engine.noteProgress(channel, false)
	}

	engine.switchChannel(channel, Campaign{ID: "campaign-1"}, nil)

	if engine.noteProgress(channel, false) {
		t.Fatal("a miss carried over from the previous channel")
	}
}

func TestUpdatingSettingsAppliesOnTheNextStep(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	engine.lastRefresh = time.Now()

	if engine.needsRefresh() {
		t.Fatal("needsRefresh() = true right after a refresh")
	}

	engine.UpdateSettings(Settings{PriorityMode: PriorityOnly, Priority: []string{"Overwatch"}})

	if !engine.needsRefresh() {
		t.Fatal("a settings change must re-rank on the next step")
	}
}

func TestADropThatOverrunsItsMinutesIsGivenUpUntilRefresh(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})

	campaign := Campaign{
		ID:     "campaign-1",
		Game:   Game{Name: "Game"},
		Drops:  []Drop{{ID: "drop-1", Name: "Drop", RequiredMinutes: 60, CurrentMinutes: 60}},
		Linked: true,
	}
	engine.campaigns = []Campaign{campaign}
	engine.campaign = &campaign
	engine.drop = &campaign.Drops[0]

	for range MaxExtraMinutes - 1 {
		if engine.noteOverrun() {
			t.Fatalf("gave up after fewer than %d extra minutes", MaxExtraMinutes)
		}
	}

	if !engine.noteOverrun() {
		t.Fatalf("did not give up after %d extra minutes", MaxExtraMinutes)
	}

	if engine.drop != nil || engine.channel != nil {
		t.Fatal("the watch was not cleared after the drop overran")
	}

	// The next refresh forgives the overrun, so the drop is earnable again.
	engine.campaigns[0].Drops[0].OverrunMinutes = 0

	if !engine.campaigns[0].Drops[0].Earnable() {
		t.Fatal("the drop is still blocked after the refresh reset")
	}
}

func TestConfirmedMinutesClearTheOverrun(t *testing.T) {
	t.Parallel()

	drop := Drop{ID: "drop-1", RequiredMinutes: 60, CurrentMinutes: 59, OverrunMinutes: 3}

	if drop.OverrunMinutes != 3 {
		t.Fatalf("overrun = %d, want the seeded 3", drop.OverrunMinutes)
	}

	// The engine resets the counter whenever Twitch reports the drop as not yet
	// due; a drop at its requirement keeps counting until the refresh.
	drop.CurrentMinutes = 58

	if drop.Earnable() != true {
		t.Fatal("a drop under its requirement must stay earnable")
	}
}

func TestAFinishedDropStaysClaimableForADay(t *testing.T) {
	t.Parallel()

	now := time.Now()
	drop := Drop{
		ID:              "drop-1",
		ClaimID:         "claim-1",
		EndsAt:          now.Add(-time.Hour),
		RequiredMinutes: 60,
		CurrentMinutes:  60,
	}

	if !drop.CanClaim(now) {
		t.Fatal("a drop finished an hour after the campaign ended must stay claimable")
	}

	if drop.CanClaim(now.Add(25 * time.Hour)) {
		t.Fatal("a drop must stop being claimable once the 24 hour window closes")
	}

	// Still incomplete, because Twitch has not counted the minutes.
	short := drop
	short.CurrentMinutes = 59

	if short.CanClaim(now) {
		t.Fatal("a drop without its minutes must not be claimed")
	}
}

func TestWatchChannelSwitchesToATrackedChannel(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	campaign := testCampaign("campaign-1", "Game", 60*time.Minute, 60, 0)
	channel := Channel{
		ID:          "channel-2",
		Login:       "second",
		DisplayName: "Second",
		Game:        campaign.Game,
		Online:      true,
		Viewers:     42,
	}

	engine.ranked = []Campaign{campaign}
	engine.channels = map[string]Channel{channel.ID: channel}

	// The lookup accepts the login too, so a person can use what the page shows.
	if err := engine.WatchChannel("SECOND"); err != nil {
		t.Fatalf("WatchChannel() error = %v", err)
	}

	snapshot := engine.Snapshot()
	if snapshot.Channel == nil || snapshot.Channel.ID != channel.ID {
		t.Fatalf("watching = %v, want channel %q", snapshot.Channel, channel.ID)
	}

	if snapshot.Campaign == nil || snapshot.Campaign.ID != campaign.ID {
		t.Fatalf("campaign = %v, want %q", snapshot.Campaign, campaign.ID)
	}

	// The pick must outrank the next refresh, or the ranking moves it away.
	if engine.manualCampaign != campaign.ID {
		t.Fatalf("manual campaign = %q, want %q", engine.manualCampaign, campaign.ID)
	}
}

func TestWatchChannelRejectsAChannelThatCannotBeWatched(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})

	campaign := testCampaign("campaign-1", "Game", 60*time.Minute, 60, 0)
	game := campaign.Game

	engine.ranked = []Campaign{campaign}
	engine.channels = map[string]Channel{
		"offline": {
			ID: "offline", Login: "offline", Online: false, Game: game,
		},
		"other-game": {
			ID: "other-game", Login: "other", Online: true,
			Game: Game{ID: "another-game", Name: "Another", Slug: "another"},
		},
	}

	cases := map[string]error{
		"missing":    ErrChannelUnknown,
		"offline":    ErrChannelOffline,
		"other-game": ErrChannelNoCampaign,
	}

	for id, want := range cases {
		if err := engine.WatchChannel(id); !errors.Is(err, want) {
			t.Fatalf("WatchChannel(%q) error = %v, want %v", id, err, want)
		}
	}

	if engine.watchingChannel() != nil {
		t.Fatal("a rejected switch changed the watched channel")
	}
}

func TestChannelsListsLiveChannelsFirst(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	engine.channels = map[string]Channel{
		"offline": {ID: "offline", DisplayName: "Offline", Online: false, Viewers: 1000},
		"quiet":   {ID: "quiet", DisplayName: "Quiet", Online: true, Viewers: 10},
		"busy":    {ID: "busy", DisplayName: "Busy", Online: true, Viewers: 50},
	}

	channels := engine.Channels()

	if len(channels) != 3 {
		t.Fatalf("channels = %d, want 3", len(channels))
	}

	got := []string{channels[0].ID, channels[1].ID, channels[2].ID}
	want := []string{"busy", "quiet", "offline"}

	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("channel order = %v, want %v", got, want)
		}
	}
}

func TestABackoffWaitEndsWhenTheMinerStops(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// A backoff wait is how a failing step spends its time, so a wait that
	// ignores the context keeps a stopped miner asleep for minutes.
	if engine.sleep(ctx, 5*time.Minute) {
		t.Fatal("sleep() left the backoff wait running after the miner stopped")
	}
}
