package miner

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPickAnyChannelFallsBackWhenTheTopCampaignHasNoStream(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		if strings.Contains(string(body), "slug-live") {
			_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": [
				{"node": {
					"broadcaster": {"id": "1", "login": "live_channel", "displayName": "Live Channel"},
					"game": {"id": "2", "name": "Live Game", "slug": "slug-live"},
					"viewersCount": 42
				}}
			]}}}}]`))

			return
		}

		// The dead campaign's game has no live stream.
		_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": []}}}}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})
	dead := testCampaign("dead", "Dead Game", 30*time.Minute, 120, 0)
	live := testCampaign("live", "Live Game", 60*time.Minute, 120, 0)
	engine.ranked = []Campaign{dead, live}

	channel, campaign, drop, err := engine.pickAnyChannel(context.Background(), client)
	if err != nil {
		t.Fatalf("pickAnyChannel() error = %v", err)
	}

	if channel == nil || campaign == nil || drop == nil {
		t.Fatalf("pickAnyChannel() = %v, %v, %v, want the live campaign", channel, campaign, drop)
	}

	if campaign.ID != "live" || channel.Login != "live_channel" {
		t.Fatalf("picked campaign %q on channel %q, want the live one", campaign.ID, channel.Login)
	}
}

// TestTheDirectoryScanLeavesOutASilentChannel checks a fresh scan does not
// walk the miner back into the channel it just gave up on.
func TestTheDirectoryScanLeavesOutASilentChannel(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": [
			{"node": {
				"broadcaster": {"id": "1", "login": "silent", "displayName": "Silent"},
				"game": {"id": "2", "name": "Live Game", "slug": "slug-live"},
				"viewersCount": 900
			}},
			{"node": {
				"broadcaster": {"id": "2", "login": "quiet", "displayName": "Quiet"},
				"game": {"id": "2", "name": "Live Game", "slug": "slug-live"},
				"viewersCount": 5
			}}
		]}}}}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	engine := NewEngine(EngineOptions{})
	campaign := testCampaign("live", "Live Game", time.Hour, 120, 0)
	engine.ranked = []Campaign{campaign}
	engine.campaign = &campaign

	channel, _, _, err := engine.pickAnyChannel(context.Background(), client)
	if err != nil {
		t.Fatalf("pickAnyChannel() error = %v", err)
	}

	if channel == nil || channel.Login != "silent" {
		t.Fatalf("channel = %v, want the busiest one before any silence", channel)
	}

	for range progressLeaveMisses {
		engine.noteProgress(Channel{ID: "1", Login: "silent"}, false)
	}

	channel, _, _, err = engine.pickAnyChannel(context.Background(), client)
	if err != nil {
		t.Fatalf("pickAnyChannel() error = %v", err)
	}

	if channel == nil || channel.Login != "quiet" {
		t.Fatalf("channel = %v, want the channel that was not left for silence", channel)
	}
}

func TestPickAnyChannelReportsNoStreamWhenEveryCampaignIsOffline(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": []}}}}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	engine := NewEngine(EngineOptions{})
	engine.ranked = []Campaign{
		testCampaign("one", "One", 30*time.Minute, 120, 0),
		testCampaign("two", "Two", 60*time.Minute, 120, 0),
	}

	channel, campaign, drop, err := engine.pickAnyChannel(context.Background(), client)
	if err != nil {
		t.Fatalf("pickAnyChannel() error = %v", err)
	}

	if channel != nil || campaign != nil || drop != nil {
		t.Fatalf("pickAnyChannel() = %v, %v, %v, want nothing", channel, campaign, drop)
	}
}

func TestAChannelThatSwitchedGameIsLeft(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})
	now := time.Now()

	active := Campaign{
		ID: "campaign-1", Game: Game{ID: "1", Name: "Fortnite", Slug: "fortnite"},
		Status: "ACTIVE", Linked: true, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour),
		Drops: []Drop{{ID: "drop-1", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour), RequiredMinutes: 60}},
	}

	watched := Channel{
		ID: "1", Login: "someone", DisplayName: "Someone",
		Game: Game{ID: "1", Name: "Fortnite", Slug: "fortnite"}, Online: true, Viewers: 500,
	}

	engine.campaign = &active
	engine.channel = &watched
	engine.channels = map[string]Channel{watched.ID: watched}

	// The channel starts streaming another game, with no slug, so it can no
	// longer earn the campaign.
	engine.ChannelGame(Channel{ID: "1", Game: Game{ID: "2", Name: "Chess"}})

	if !engine.takeSwitchRequest() {
		t.Fatal("the engine did not ask for another channel after the game change")
	}

	// The recorded channel carries the new game with no slug, so it can no
	// longer earn the campaign.
	recorded, ok := engine.channels[watched.ID]
	if !ok {
		t.Fatal("the channel disappeared from the tracked set")
	}

	if recorded.Game.Name != "Chess" {
		t.Fatalf("recorded game = %q, want Chess", recorded.Game.Name)
	}

	if engine.channelEarns(recorded, active) {
		t.Fatal("a channel that switched game must not earn the campaign")
	}
}

func TestAStreamUpEventConfirmsTheStreamBeforeItCounts(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		if strings.Contains(string(body), "VideoPlayerStreamInfoOverlayChannel") {
			_, _ = w.Write([]byte(`[{"data": {"user": {
				"id": "2", "login": "better", "displayName": "Better",
				"stream": {"id": "9", "viewersCount": 100,
					"game": {"id": "2", "displayName": "Overwatch", "slug": "overwatch"}}
			}}}]`))

			return
		}

		_, _ = w.Write([]byte(`[{"data": {}}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	engine := NewEngine(EngineOptions{
		Settings: Settings{
			PriorityMode: PriorityEndingSoonest,
			Priority:     []string{"Overwatch", "Fortnite"},
		},
		OnlineDelay: 20 * time.Millisecond,
	})
	engine.client = client

	// The watched channel plays the second game on the priority list.
	watched := Channel{
		ID: "1", Online: true, Viewers: 500,
		Game: Game{ID: "1", Name: "Fortnite", Slug: "fortnite"},
	}
	// This one plays the first game, so it outranks the watched channel once it
	// is really live.
	better := Channel{
		ID: "2", Login: "better", DisplayName: "Better",
		Game: Game{ID: "2", Name: "Overwatch", Slug: "overwatch"},
	}

	engine.channel = &watched
	engine.channels = map[string]Channel{watched.ID: watched, better.ID: better}

	engine.ChannelState(Channel{ID: better.ID, Online: true})

	if tracked(engine, better.ID).Online {
		t.Fatal("a stream-up event marked the channel online at once")
	}

	waitFor(t, func() bool { return tracked(engine, better.ID).Online })

	if got := tracked(engine, better.ID).Viewers; got != 100 {
		t.Fatalf("viewers = %d, want the checked stream's 100", got)
	}

	if !engine.takeSwitchRequest() {
		t.Fatal("the confirmed channel did not ask for a switch")
	}
}

func TestAStreamUpFromAnUnprioritizedGameDoesNotSwitch(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		if strings.Contains(string(body), "VideoPlayerStreamInfoOverlayChannel") {
			_, _ = w.Write([]byte(`[{"data": {"user": {
				"id": "2", "login": "busy", "displayName": "Busy",
				"stream": {"id": "9", "viewersCount": 900,
					"game": {"id": "2", "displayName": "Chess", "slug": "chess"}}
			}}}]`))

			return
		}

		_, _ = w.Write([]byte(`[{"data": {}}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	engine := NewEngine(EngineOptions{OnlineDelay: 20 * time.Millisecond})
	engine.client = client

	watched := Channel{
		ID: "1", Login: "watched", DisplayName: "Watched", Online: true, Viewers: 5,
		Game: Game{ID: "1", Name: "Fortnite", Slug: "fortnite"},
	}
	busy := Channel{
		ID: "2", Login: "busy", DisplayName: "Busy",
		Game: Game{ID: "2", Name: "Chess", Slug: "chess"},
	}

	engine.channel = &watched
	engine.channels = map[string]Channel{watched.ID: watched, busy.ID: busy}

	engine.ChannelState(Channel{ID: busy.ID, Online: true})
	waitFor(t, func() bool { return tracked(engine, busy.ID).Online })

	// The confirmation marks the channel online before it decides whether to
	// switch, so give it a beat to reach that decision.
	time.Sleep(20 * time.Millisecond)

	// Neither game is in the priority list, so the busier stream must not move
	// the miner away from the campaign it is already earning.
	if engine.takeSwitchRequest() {
		t.Fatal("a busier stream in an unprioritized game asked for a switch")
	}
}

// TestTheTrackedPickLeavesOutASilentChannel checks the pick prefers another
// channel of the same campaign after a silent streak, and still uses the silent
// one when it is the only channel left, because a channel that may count beats
// no channel at all.
func TestTheTrackedPickLeavesOutASilentChannel(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})

	campaign := testCampaign("held", "Held Game", 120*time.Minute, 60, 0)
	engine.ranked = []Campaign{campaign}
	engine.campaign = &campaign

	silent := Channel{ID: "1", Login: "silent", Online: true, Viewers: 900, Game: campaign.Game}
	quiet := Channel{ID: "2", Login: "quiet", Online: true, Viewers: 5, Game: campaign.Game}
	engine.channels = map[string]Channel{silent.ID: silent, quiet.ID: quiet}

	if channel, _, _ := engine.bestTrackedChannel(); channel == nil || channel.ID != silent.ID {
		t.Fatalf("channel = %v, want the busiest one before any silence", channel)
	}

	for range progressLeaveMisses {
		engine.noteProgress(silent, false)
	}

	channel, picked, _ := engine.bestTrackedChannel()
	if channel == nil || channel.ID != quiet.ID {
		t.Fatalf("channel = %v, want the channel that was not left for silence", channel)
	}

	if picked == nil || picked.ID != campaign.ID {
		t.Fatalf("campaign = %v, want the held campaign", picked)
	}

	// The silent channel is the only one this campaign has.
	engine.channels = map[string]Channel{silent.ID: silent}

	channel, _, _ = engine.bestTrackedChannel()
	if channel == nil || channel.ID != silent.ID {
		t.Fatalf("channel = %v, want the silent channel as the last resort", channel)
	}

	// The cooldown ends, so the channel is a normal candidate again.
	engine.silentUntil[silent.ID] = time.Now().Add(-time.Second)

	engine.channels = map[string]Channel{silent.ID: silent, quiet.ID: quiet}

	channel, _, _ = engine.bestTrackedChannel()
	if channel == nil || channel.ID != silent.ID {
		t.Fatalf("channel = %v, want the silent channel back once its cooldown ended", channel)
	}
}

func TestTheChannelPickFollowsTheCurrentCampaign(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})

	held := testCampaign("held", "Held Game", 120*time.Minute, 60, 0)
	other := testCampaign("other", "Other Game", 120*time.Minute, 60, 0)

	engine.ranked = []Campaign{held, other}
	engine.campaign = &held

	heldChannel := Channel{ID: "1", Login: "held", Online: true, Viewers: 5, Game: held.Game}
	busy := Channel{ID: "2", Login: "busy", Online: true, Viewers: 900, Game: other.Game}
	engine.channels = map[string]Channel{heldChannel.ID: heldChannel, busy.ID: busy}

	channel, campaign, drop := engine.bestTrackedChannel()
	if channel == nil || channel.ID != heldChannel.ID {
		t.Fatalf("channel = %v, want the channel of the campaign being mined", channel)
	}

	if campaign == nil || campaign.ID != held.ID {
		t.Fatalf("campaign = %v, want the campaign being mined", campaign)
	}

	if drop == nil {
		t.Fatal("the pick lost the drop")
	}
}

// tracked returns a copy of a tracked channel, so a test never reads the
// engine's map without its lock.
func tracked(engine *Engine, id string) Channel {
	for _, channel := range engine.Channels() {
		if channel.ID == id {
			return channel
		}
	}

	return Channel{}
}

func TestAStreamDownEventCancelsThePendingCheck(t *testing.T) {
	t.Parallel()

	var checks atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		checks.Add(1)
		_, _ = w.Write([]byte(`[{"data": {}}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	engine := NewEngine(EngineOptions{OnlineDelay: 40 * time.Millisecond})
	engine.client = client

	channel := Channel{ID: "1", Login: "one", DisplayName: "One"}
	engine.channels = map[string]Channel{channel.ID: channel}

	engine.ChannelState(Channel{ID: channel.ID, Online: true})
	engine.ChannelState(Channel{ID: channel.ID, Online: false})

	// Longer than the delay: the check must never run.
	time.Sleep(150 * time.Millisecond)

	if tracked(engine, channel.ID).Online {
		t.Fatal("the channel came online after its stream ended")
	}

	if checks.Load() != 0 {
		t.Fatalf("stream checks = %d, want 0", checks.Load())
	}
}

func TestAWatchedChannelGoingOfflineAsksForASwitch(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})

	watched := Channel{ID: "1", DisplayName: "Someone", Online: true, Game: Game{ID: "1", Name: "Fortnite", Slug: "fortnite"}}

	engine.channel = &watched
	engine.channels = map[string]Channel{watched.ID: watched}

	engine.ChannelState(Channel{ID: "1", Online: false})

	if !engine.takeSwitchRequest() {
		t.Fatal("the watched channel going offline did not ask for a switch")
	}
}

func TestALowerPriorityChannelDoesNotAskForASwitch(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{
		PriorityMode: PriorityEndingSoonest,
		Priority:     []string{"Overwatch", "Fortnite"},
	}})

	watched := Channel{ID: "1", Online: true, Viewers: 100, Game: Game{ID: "1", Name: "Overwatch", Slug: "overwatch"}}
	other := Channel{ID: "2", Online: true, Viewers: 900, Game: Game{ID: "2", Name: "Fortnite", Slug: "fortnite"}}

	engine.channel = &watched
	engine.channels = map[string]Channel{watched.ID: watched, other.ID: other}

	// More viewers, but a lower priority game: no switch.
	engine.ChannelState(other)

	if engine.takeSwitchRequest() {
		t.Fatal("a lower priority channel asked for a switch")
	}
}

func TestAViewerChangeOnTheWatchedChannelDoesNotSwitch(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{})

	watched := Channel{
		ID: "1", DisplayName: "Someone", Online: true, Viewers: 500,
		Game: Game{ID: "1", Name: "Fortnite", Slug: "fortnite"},
	}

	engine.channel = &watched
	engine.channels = map[string]Channel{watched.ID: watched}

	// The event payload carries no game, only the viewer count.
	engine.ChannelState(Channel{ID: "1", Online: true, Viewers: 900})

	if engine.takeSwitchRequest() {
		t.Fatal("a viewer change on the watched channel asked for a switch")
	}

	engine.ChannelState(Channel{ID: "1", Online: true, Viewers: 900})

	if engine.takeSwitchRequest() {
		t.Fatal("a second viewer change asked for a switch")
	}
}

func TestTheAvailableDropsCheckFiltersChannels(t *testing.T) {
	t.Parallel()

	newServer := func(calls *atomic.Int32) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)

			body, _ := io.ReadAll(r.Body)

			if strings.Contains(string(body), "DropsHighlightService_AvailableDrops") {
				// Only the busy channel pays out the campaign.
				if strings.Contains(string(body), `"channelID":"1"`) {
					_, _ = w.Write([]byte(`[{"data": {"channel": {"viewerDropCampaigns": [{"id": "campaign-1"}]}}}]`))

					return
				}

				_, _ = w.Write([]byte(`[{"data": {"channel": {"viewerDropCampaigns": []}}}]`))

				return
			}

			_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": [
				{"node": {
					"broadcaster": {"id": "2", "login": "quiet", "displayName": "Quiet"},
					"game": {"id": "9", "displayName": "Game", "slug": "game"},
					"viewersCount": 10
				}},
				{"node": {
					"broadcaster": {"id": "1", "login": "busy", "displayName": "Busy"},
					"game": {"id": "9", "displayName": "Game", "slug": "game"},
					"viewersCount": 50
				}}
			]}}}}]`))
		}))
	}

	campaign := testCampaign("campaign-1", "Game", 60*time.Minute, 60, 0)

	// With the setting off, the channels pass as they are and no check runs.
	var offCalls atomic.Int32
	offServer := newServer(&offCalls)
	defer offServer.Close()

	offClient := NewClient("token", ClientOptions{HTTPClient: offServer.Client()})
	offClient.gqlURL = offServer.URL

	engine := NewEngine(EngineOptions{Settings: Settings{PriorityMode: PriorityEndingSoonest}})
	engine.client = offClient

	channels, err := engine.channelsForCampaign(context.Background(), offClient, campaign, newScanCache())
	if err != nil {
		t.Fatalf("channelsForCampaign() error = %v", err)
	}

	if len(channels) != 2 {
		t.Fatalf("channels = %d, want both without the check", len(channels))
	}

	if offCalls.Load() != 1 {
		t.Fatalf("requests = %d, want the directory call only", offCalls.Load())
	}

	// With the setting on, only the channel Twitch lists the campaign under
	// survives, and the check costs one call per candidate.
	var onCalls atomic.Int32
	onServer := newServer(&onCalls)
	defer onServer.Close()

	onClient := NewClient("token", ClientOptions{HTTPClient: onServer.Client()})
	onClient.gqlURL = onServer.URL

	engine = NewEngine(EngineOptions{Settings: Settings{
		PriorityMode:        PriorityEndingSoonest,
		AvailableDropsCheck: true,
	}})
	engine.client = onClient

	channels, err = engine.channelsForCampaign(context.Background(), onClient, campaign, newScanCache())
	if err != nil {
		t.Fatalf("channelsForCampaign() error = %v", err)
	}

	if len(channels) != 1 || channels[0].Login != "busy" {
		t.Fatalf("channels = %v, want only the paying channel", channels)
	}

	if onCalls.Load() != 3 {
		t.Fatalf("requests = %d, want the directory plus one check per channel", onCalls.Load())
	}
}

// TestAScanAsksEachGameDirectoryOnce checks the expensive half of a refresh.
// Every campaign of one game can only be earned in the same channels, so a scan
// asks that game's directory once and shares the answer between its campaigns.
func TestAScanAsksEachGameDirectoryOnce(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)

		_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": [
			{"node": {"broadcaster": {"id": "1", "login": "busy", "displayName": "Busy"}, "viewersCount": 50, "game": {"id": "9", "name": "Game", "slug": "game"}}},
			{"node": {"broadcaster": {"id": "2", "login": "quiet", "displayName": "Quiet"}, "viewersCount": 10, "game": {"id": "9", "name": "Game", "slug": "game"}}}
		]}}}}]`))
	}))
	t.Cleanup(server.Close)

	// Two campaigns of one game, which is what a running event and a later one
	// of the same game look like while both are ranked.
	game := Game{ID: "9", Name: "Game", Slug: "game"}
	ranked := []Campaign{
		{ID: "campaign-1", Status: "ACTIVE", Game: game},
		{ID: "campaign-2", Status: "ACTIVE", Game: game},
	}

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	client.limiter = NewLimiter(1000)

	engine := NewEngine(EngineOptions{})
	engine.gatherChannels(context.Background(), client, ranked)

	if got := calls.Load(); got != 1 {
		t.Fatalf("directory requests = %d, want one for the game both campaigns share", got)
	}

	// A saved call is only an improvement when the shared answer still fills the
	// set, or an empty set would pass the count above.
	if got := len(engine.channels); got != 2 {
		t.Fatalf("tracked channels = %d, want the two the directory named", got)
	}
}

// TestTheAvailableDropsCheckAsksEachChannelOnce checks the other half of a scan's
// cost. A channel's available drops are a fact about the channel, not about the
// campaign, so every campaign of that game reuses the one answer.
func TestTheAvailableDropsCheckAsksEachChannelOnce(t *testing.T) {
	t.Parallel()

	var checks atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		if strings.Contains(string(body), "DropsHighlightService_AvailableDrops") {
			checks.Add(1)

			_, _ = w.Write([]byte(`[{"data": {"channel": {"viewerDropCampaigns": [{"id": "campaign-1"}, {"id": "campaign-2"}]}}}]`))

			return
		}

		_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": [
			{"node": {"broadcaster": {"id": "1", "login": "busy", "displayName": "Busy"}, "viewersCount": 50, "game": {"id": "9", "name": "Game", "slug": "game"}}}
		]}}}}]`))
	}))
	t.Cleanup(server.Close)

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	client.limiter = NewLimiter(1000)

	game := Game{ID: "9", Name: "Game", Slug: "game"}
	engine := NewEngine(EngineOptions{Settings: Settings{AvailableDropsCheck: true}})
	engine.client = client

	// Two campaigns of one game, ranked in the same scan.
	engine.gatherChannels(context.Background(), client, []Campaign{
		{ID: "campaign-1", Status: "ACTIVE", Game: game},
		{ID: "campaign-2", Status: "ACTIVE", Game: game},
	})

	if got := checks.Load(); got != 1 {
		t.Fatalf("available drops checks = %d, want one for the single channel both campaigns share", got)
	}

	// A saved call is only an improvement when the shared answer still filters
	// the way a per-campaign check did.
	if got := len(engine.channels); got != 1 {
		t.Fatalf("tracked channels = %d, want the one that pays out", got)
	}
}

// TestTheTrackedSetNeverGrowsPastThePoolCap checks the assumption the topic
// budget rests on. The websocket spreads its topics over eight connections of
// fifty, and a set larger than that pool keeps every topic on its hash
// connection, which is the overflow the layout exists to prevent. So the cap has
// to hold here, where the set is built.
func TestTheTrackedSetNeverGrowsPastThePoolCap(t *testing.T) {
	t.Parallel()

	// Enough campaigns to offer more channels than the miner can track, each
	// naming its own so the set is not the same three channels repeated.
	const campaigns = 90

	rng := rand.New(rand.NewSource(7))

	// game-<index> answers with three channels nobody else names.
	channelsFor := func(slug string) []string {
		out := make([]string, 0, 3)

		for range 3 {
			id := fmt.Sprintf("%010d", rng.Int63n(10_000_000_000))
			out = append(out, fmt.Sprintf(
				`{"node": {"broadcaster": {"id": %q, "login": "channel-%s", "displayName": "Channel"}, "viewersCount": 100, "game": {"id": "1", "name": "Game", "slug": %q}}}`,
				id, id, slug))
		}

		return out
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		slug := "game"
		if match := strings.Index(string(body), `"slug":"game-`); match >= 0 {
			slug = string(body)[match+8:]

			if end := strings.Index(slug, `"`); end >= 0 {
				slug = slug[:end]
			}
		}

		_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": [` +
			strings.Join(channelsFor(slug), ",") + `]}}}}]`))
	}))
	t.Cleanup(server.Close)

	ranked := make([]Campaign, 0, campaigns)
	for index := range campaigns {
		ranked = append(ranked, Campaign{
			ID:     fmt.Sprintf("campaign-%d", index),
			Status: "ACTIVE",
			Game:   Game{Slug: fmt.Sprintf("game-%d", index)},
		})
	}

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	// The cap is the subject, not the request rate: a limiter at the shipped
	// rate would spend eighteen seconds before the set is even built.
	client.limiter = NewLimiter(1000)

	engine := NewEngine(EngineOptions{})
	engine.gatherChannels(context.Background(), client, ranked)

	// The set the cap allows must actually be reachable, or this proves nothing.
	if got := len(engine.channels); got < maxTrackedChannels {
		t.Fatalf("tracked channels = %d, want the cap of %d reached first", got, maxTrackedChannels)
	}

	if got := len(engine.channels); got > maxTrackedChannels {
		t.Fatalf("tracked channels = %d, want at most %d", got, maxTrackedChannels)
	}

	// The watched channel keeps its place when the scan misses it, and that
	// replacement must not push the set past the cap either.
	watched := Channel{ID: "9999999999", Login: "watched", Online: true}
	engine.channel = &watched

	engine.gatherChannels(context.Background(), client, ranked)

	if got := len(engine.channels); got != maxTrackedChannels {
		t.Fatalf("tracked channels = %d after the watched channel joined, want %d", got, maxTrackedChannels)
	}

	if _, ok := engine.channels[watched.ID]; !ok {
		t.Fatal("the watched channel was dropped for the cap, want it kept")
	}
}
