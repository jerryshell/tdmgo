package miner

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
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

	// The channel is left out of the next picks, so the miner does not bounce
	// back to the channel it just gave up on.
	if !engine.leftForSilence(channel.ID) {
		t.Fatal("a channel left for silence is still picked")
	}
}

// TestARefreshDoesNotForgetASilentChannel checks the streak survives a refresh
// that picks the channel again. A refresh runs before every few beats, so a
// reset there would hold the leave rule out of reach for good.
func TestARefreshDoesNotForgetASilentChannel(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	campaign := testCampaign("campaign-1", "Game", time.Hour, 30, 0)
	drop := campaign.Drops[0]
	channel := Channel{ID: "1", Login: "someone", DisplayName: "Someone"}

	engine.switchChannel(channel, campaign, &drop)

	for range progressWarnMisses {
		engine.noteProgress(channel, false)
	}

	// A refresh picks the same channel again.
	engine.switchChannel(channel, campaign, &drop)

	if got := engine.progressMisses; got != progressWarnMisses {
		t.Fatalf("progressMisses = %d after the same channel was picked again, want %d", got, progressWarnMisses)
	}

	// Another channel does start with a clean slate.
	engine.switchChannel(Channel{ID: "2", Login: "other", DisplayName: "Other"}, campaign, &drop)

	if got := engine.progressMisses; got != 0 {
		t.Fatalf("progressMisses = %d after a switch to another channel, want 0", got)
	}
}

// TestTheWatchContinuesWhileTheMinerIsBusy checks the beat goroutine fills the
// gap while the mining loop is elsewhere. A refresh takes about a minute of
// GraphQL calls, and Twitch counts a beat only while the payload keeps arriving.
func TestTheWatchContinuesWhileTheMinerIsBusy(t *testing.T) {
	t.Parallel()

	server, heads := watchServer(t, []string{"seg1.ts"})

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL + "/gql"
	client.usherURL = server.URL + "/hls/"

	engine := NewEngine(EngineOptions{})
	engine.client = client

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	go engine.keepBeating(ctx, 150*time.Millisecond)

	// Nothing is watched, so nothing is sent.
	time.Sleep(200 * time.Millisecond)

	if got := atomic.LoadInt32(heads); got != 0 {
		t.Fatalf("watch payloads = %d with no channel watched, want 0", got)
	}

	campaign := testCampaign("campaign-1", "Game", time.Hour, 30, 0)
	drop := campaign.Drops[0]
	engine.switchChannel(Channel{ID: "1", Login: "channel", DisplayName: "Channel"}, campaign, &drop)

	waitFor(t, func() bool { return atomic.LoadInt32(heads) > 0 })

	beats := atomic.LoadInt32(heads)

	// The mining loop is stuck in a refresh here, so the beat has to keep going.
	time.Sleep(400 * time.Millisecond)

	if got := atomic.LoadInt32(heads); got <= beats {
		t.Fatalf("watch payloads = %d after 400ms with the miner busy, want more than %d", got, beats)
	}

	// The beat stops with the engine.
	cancel()

	time.Sleep(100 * time.Millisecond)

	paused := atomic.LoadInt32(heads)

	time.Sleep(300 * time.Millisecond)

	if got := atomic.LoadInt32(heads); got != paused {
		t.Fatalf("watch payloads = %d after the beat was cancelled, want %d", got, paused)
	}
}

// TestAStoppedMinerSendsNoHeartbeat checks a stopped account holds no beat. The
// mining loop keeps running while stopped, so the beat goroutine needs the same
// answer from the engine.
func TestAStoppedMinerSendsNoHeartbeat(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	channel := Channel{ID: "1", Login: "channel", DisplayName: "Channel"}

	engine.channel = &channel
	engine.lastHeartbeat = time.Now().Add(-time.Minute)
	engine.Stop()

	if _, due := engine.beatDue(time.Now(), heartbeatInterval); due {
		t.Fatal("a stopped miner sent a watch payload")
	}

	engine.Start()

	if _, due := engine.beatDue(time.Now(), heartbeatInterval); !due {
		t.Fatal("a running miner sent no watch payload for a stale channel")
	}
}

// TestTheBeatOnlyFillsAGap pins the relation between the two intervals: the
// mining loop's own beat lands inside the gap budget, so the goroutine fills a
// stall and never doubles a payload on a normal beat.
func TestTheBeatOnlyFillsAGap(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	channel := Channel{ID: "1", Login: "channel", DisplayName: "Channel"}
	now := time.Now()

	engine.channel = &channel
	engine.lastHeartbeat = now

	if _, due := engine.beatDue(now.Add(heartbeatInterval), heartbeatGap); due {
		t.Fatal("the beat goroutine sent a second payload on a normal beat")
	}

	if _, due := engine.beatDue(now.Add(heartbeatGap), heartbeatGap); !due {
		t.Fatal("the beat goroutine did not fill a stale gap")
	}

	// The send is recorded, so one gap gets one payload.
	if _, due := engine.beatDue(now.Add(heartbeatGap), heartbeatGap); due {
		t.Fatal("the beat goroutine sent twice for one gap")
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

	engine.UpdateSettings(Settings{PriorityOnly: true, Priority: []string{"Overwatch"}})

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

	campaign := testCampaign("campaign-1", "Game", 60*time.Minute, 30, 0)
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

	campaign := testCampaign("campaign-1", "Game", 60*time.Minute, 30, 0)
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

// TestAClaimSendsTheWatchPayloadAgain checks the beat that follows a claim.
// Twitch takes a few seconds to move a channel to its next drop, and only a new
// watch payload starts it, so the engine sends one instead of waiting for the
// mining loop's next beat.
func TestAClaimSendsTheWatchPayloadAgain(t *testing.T) {
	t.Parallel()

	server, heads := watchServer(t, []string{"seg1.ts"})

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL + "/gql"
	client.usherURL = server.URL + "/hls/"

	engine := NewEngine(EngineOptions{})
	engine.client = client
	engine.claimBeatDelay = 10 * time.Millisecond

	campaign := testCampaign("campaign-1", "Game", time.Hour, 60, 60)
	campaign.Drops[0].ClaimID = "instance-1"
	engine.campaigns = []Campaign{campaign}

	channel := Channel{ID: "1", Login: "channel", DisplayName: "Channel", Online: true}
	engine.channel = &channel

	engine.ClaimIDReported(campaign.Drops[0].ID, "instance-1")

	waitFor(t, func() bool { return atomic.LoadInt32(heads) > 0 })

	beat := false
	for _, entry := range engine.log.Entries(0, 0) {
		if entry.Level == LevelCall && strings.Contains(entry.Message, "after the claim") {
			beat = true
		}
	}

	if !beat {
		t.Fatalf("log = %v, want the claim's own watch payload named", engine.log.Entries(0, 0))
	}
}

// TestAClaimOnAStoppedEngineSendsNoBeat checks a stopped account keeps quiet. The
// claim still arrives, and a payload for a miner nobody asked to run would count
// watch time the person turned off.
func TestAClaimOnAStoppedEngineSendsNoBeat(t *testing.T) {
	t.Parallel()

	server, heads := watchServer(t, []string{"seg1.ts"})

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL + "/gql"
	client.usherURL = server.URL + "/hls/"

	engine := NewEngine(EngineOptions{})
	engine.client = client
	engine.claimBeatDelay = 10 * time.Millisecond

	campaign := testCampaign("campaign-1", "Game", time.Hour, 60, 60)
	campaign.Drops[0].ClaimID = "instance-1"
	engine.campaigns = []Campaign{campaign}

	channel := Channel{ID: "1", Login: "channel", DisplayName: "Channel", Online: true}
	engine.channel = &channel

	engine.Stop()
	engine.ClaimIDReported(campaign.Drops[0].ID, "instance-1")

	time.Sleep(300 * time.Millisecond)

	if got := atomic.LoadInt32(heads); got != 0 {
		t.Fatalf("watch payloads = %d after a claim on a stopped engine, want 0", got)
	}
}

// benchmarkInventory fills an engine with the shape a busy account sees: 126
// campaigns, ten drops each, which is what the captured dashboard response in
// testdata holds.
func benchmarkInventory(engine *Engine, campaigns int) {
	now := time.Now()

	engine.campaigns = make([]Campaign, 0, campaigns)

	for index := range campaigns {
		campaign := Campaign{
			ID:       fmt.Sprintf("campaign-%d", index),
			Name:     fmt.Sprintf("Campaign %d", index),
			Game:     Game{Name: fmt.Sprintf("Game %d", index), Slug: fmt.Sprintf("game-%d", index)},
			Status:   "ACTIVE",
			Linked:   true,
			StartsAt: now.Add(-time.Hour),
			EndsAt:   now.Add(24 * time.Hour),
		}

		for drop := range 10 {
			campaign.Drops = append(campaign.Drops, Drop{
				ID:              fmt.Sprintf("drop-%d-%d", index, drop),
				CampaignID:      campaign.ID,
				StartsAt:        now.Add(-time.Hour),
				EndsAt:          now.Add(24 * time.Hour),
				RequiredMinutes: 60,
				CurrentMinutes:  drop * 5,
				Benefits:        []Benefit{{ID: "benefit", Name: "Reward"}},
			})
		}

		engine.campaigns = append(engine.campaigns, campaign)
	}
}

// BenchmarkStatusSnapshot measures the state the dashboard asks for every five
// seconds, which must not grow with the inventory.
func BenchmarkStatusSnapshot(b *testing.B) {
	engine := NewEngine(EngineOptions{})
	benchmarkInventory(engine, 126)

	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		engine.StatusSnapshot()
	}
}

// BenchmarkSnapshot measures the same state with the inventory copied, which is
// what every status call used to pay.
func BenchmarkSnapshot(b *testing.B) {
	engine := NewEngine(EngineOptions{})
	benchmarkInventory(engine, 126)

	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		engine.Snapshot()
	}
}

// TestTheStatusSnapshotLeavesTheInventoryOut guards the call the dashboard makes
// every five seconds. The inventory has its own call, so copying it here was
// work nobody read: 126 campaigns of ten drops cost a third of a millisecond and
// a copy of every drop, twelve times a minute, for an answer that never used
// them.
func TestTheStatusSnapshotLeavesTheInventoryOut(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	benchmarkInventory(engine, 2)
	engine.UpdateSettings(Settings{PriorityMode: PriorityEndingSoonest})

	status := engine.StatusSnapshot()
	full := engine.Snapshot()

	if len(status.Campaigns) != 0 || len(status.Games) != 0 {
		t.Fatalf("the status snapshot carries %d campaign(s) and %d game(s), want none",
			len(status.Campaigns), len(status.Games))
	}

	if len(full.Campaigns) != 2 || len(full.Games) != 2 {
		t.Fatalf("the full snapshot carries %d campaign(s) and %d game(s), want 2 of each",
			len(full.Campaigns), len(full.Games))
	}

	// Everything else the dashboard reads is there.
	if status.State != full.State || status.Stopped != full.Stopped {
		t.Fatalf("status = %+v, full = %+v: the state differs", status, full)
	}

	if status.Settings.PriorityMode != PriorityEndingSoonest {
		t.Fatalf("settings = %+v, want the running settings", status.Settings)
	}
}
