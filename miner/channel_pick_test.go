package miner

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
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
	dead := testCampaign("dead", "Dead Game", 30*time.Minute, 10, 0)
	live := testCampaign("live", "Live Game", 60*time.Minute, 10, 0)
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
	campaign := testCampaign("live", "Live Game", time.Hour, 10, 0)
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
		testCampaign("one", "One", 30*time.Minute, 10, 0),
		testCampaign("two", "Two", 60*time.Minute, 10, 0),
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

func TestADirectoryChannelIsNotSecondGuessed(t *testing.T) {
	t.Parallel()

	newServer := func(calls *atomic.Int32) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)

			body, _ := io.ReadAll(r.Body)

			if strings.Contains(string(body), "DropsHighlightService_AvailableDrops") {
				// Twitch names a campaign of another game, or nothing at all: an
				// event campaign is not named per channel.
				_, _ = w.Write([]byte(dropsEntries(body, func(channelID string) string {
					return dropsPaying(channelID, "campaign-2")
				})))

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

	// The directory this campaign was scanned through already carries the drops
	// filter: Twitch answers it for channels streaming the game with drops
	// enabled. Asking each channel which campaigns it pays out, and dropping it
	// unless the answer names this campaign, emptied every event campaign: a
	// category with hundreds of live channels answered "nobody streams this" and
	// the drop was missed in silence.
	campaign := testCampaign("campaign-1", "Game", 60*time.Minute, 30, 0)

	var calls atomic.Int32
	server := newServer(&calls)
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	client.limiter = NewLimiter(1000)

	engine := NewEngine(EngineOptions{Settings: Settings{
		PriorityMode:        PriorityEndingSoonest,
		AvailableDropsCheck: true,
	}})
	engine.client = client

	engine.gatherChannels(context.Background(), client, []Campaign{campaign})

	if got := len(engine.channels); got != 2 {
		t.Fatalf("tracked channels = %d, want both the directory returned", got)
	}

	// The directory answer is the filter, so the check asks nothing at all.
	if got := calls.Load(); got != 1 {
		t.Fatalf("requests = %d, want the directory call only", got)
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

// aclServer answers a scan of an allow-list campaign: every login it is asked
// about is live, and the available drops answer comes from drops. The returned
// counter counts the available drops requests.
func aclServer(t *testing.T, logins map[string]string, drops func(channelID string) string) (http.Handler, *atomic.Int32) {
	t.Helper()

	var checks atomic.Int32

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		switch {
		case strings.Contains(string(body), "VideoPlayerStreamInfoOverlayChannel"):
			entries := make([]string, 0, len(logins))

			for login, id := range logins {
				if !strings.Contains(string(body), `"`+login+`"`) {
					continue
				}

				entries = append(entries, `{"data": {"user": {"id": "`+id+`", "login": "`+login+
					`", "displayName": "`+login+`", "stream": {"viewersCount": 10, "game": {"id": "9", "name": "Game", "slug": "game"}}}}}`)
			}

			_, _ = w.Write([]byte("[" + strings.Join(entries, ",") + "]"))
		case strings.Contains(string(body), "DropsHighlightService_AvailableDrops"):
			checks.Add(1)

			_, _ = w.Write([]byte(dropsEntries(body, drops)))
		}
	})

	return handler, &checks
}

// aclCampaign is a campaign that names the channels it can be earned on, which
// is the half of a scan the available drops check still decides: those channels
// do not come from a drops filtered directory.
func aclCampaign(id string, logins ...string) Campaign {
	campaign := testCampaign(id, "Game", 60*time.Minute, 30, 0)
	campaign.AllowChannels = make([]Channel, 0, len(logins))

	for index, login := range logins {
		campaign.AllowChannels = append(campaign.AllowChannels, Channel{
			ID: strconv.Itoa(index + 1), Login: login, DisplayName: login, ACL: true,
		})
	}

	return campaign
}

// TestTheAvailableDropsCheckAsksEachChannelOnce checks the other half of a scan's
// cost. A channel's available drops are a fact about the channel, not about the
// campaign, so every campaign of that game reuses the one answer.
func TestTheAvailableDropsCheckAsksEachChannelOnce(t *testing.T) {
	t.Parallel()

	handler, checks := aclServer(t, map[string]string{"busy": "1"}, func(channelID string) string {
		return dropsPaying(channelID, "campaign-1")
	})

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	client.limiter = NewLimiter(1000)

	engine := NewEngine(EngineOptions{Settings: Settings{
		PriorityMode:        PriorityEndingSoonest,
		AvailableDropsCheck: true,
	}})
	engine.client = client

	engine.gatherChannels(context.Background(), client, []Campaign{
		aclCampaign("campaign-1", "busy"),
		aclCampaign("campaign-2", "busy"),
	})

	if checks.Load() != 1 {
		t.Fatalf("available drops requests = %d, want one for the one channel", checks.Load())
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

	var (
		rngMu sync.Mutex
		rng   = rand.New(rand.NewSource(7))
	)

	// game-<index> answers with three channels nobody else names.
	channelsFor := func(slug string) []string {
		out := make([]string, 0, 3)

		// Two directories of a scan can be in flight at once, so the generator is
		// shared under a lock; the cap is the subject, not the order the IDs are
		// handed out in.
		rngMu.Lock()
		defer rngMu.Unlock()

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

// channelIDPattern reads the channel IDs out of a batched available drops
// request, so a test server answers one entry per operation.
var channelIDPattern = regexp.MustCompile(`"channelID":"([^"]+)"`)

// dropIDPattern reads the campaign ID out of a detail request.
var dropIDPattern = regexp.MustCompile(`"dropID":"([^"]+)"`)

// slugPattern reads the game slug out of a directory request.
var slugPattern = regexp.MustCompile(`"slug":"([^"]+)"`)

// dropsEntries answers one available drops entry per channel ID in a request
// body, in reverse order. Twitch promises no order for a batch, so each entry
// names its own channel and a reader that goes by position has to fail.
func dropsEntries(body []byte, entry func(channelID string) string) string {
	ids := channelIDPattern.FindAllStringSubmatch(string(body), -1)

	parts := make([]string, 0, len(ids))
	for index := len(ids) - 1; index >= 0; index-- {
		parts = append(parts, entry(ids[index][1]))
	}

	return "[" + strings.Join(parts, ",") + "]"
}

// dropsPaying is the answer of a channel Twitch lists the campaign under.
func dropsPaying(channelID, campaignID string) string {
	return `{"data": {"channel": {"id": "` + channelID + `", "viewerDropCampaigns": [{"id": "` + campaignID + `"}]}}}`
}

// directoryHandler answers a game directory request with one channel named after
// the game's slug, after holding the request for delay. The hold is what lets a
// test see how many requests a scan has in flight.
func directoryHandler(t *testing.T, delay time.Duration) http.Handler {
	t.Helper()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if delay > 0 {
			time.Sleep(delay)
		}

		body, _ := io.ReadAll(r.Body)

		match := slugPattern.FindStringSubmatch(string(body))
		if len(match) != 2 {
			t.Errorf("directory request names no slug: %s", body)

			return
		}

		slug := match[1]

		_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": [
			{"node": {"broadcaster": {"id": "` + slug + `", "login": "` + slug + `", "displayName": "Channel"}, "viewersCount": 100, "game": {"id": "9", "name": "Game", "slug": "` + slug + `"}}}
		]}}}}]`))
	})
}

// gameScanCampaigns is one campaign of its own game per game, which is the list
// a scan of several games walks.
func gameScanCampaigns(games int) []Campaign {
	out := make([]Campaign, 0, games)

	for index := range games {
		slug := fmt.Sprintf("game-%d", index)
		out = append(out, Campaign{
			ID:     "campaign-" + slug,
			Status: "ACTIVE",
			Game:   Game{ID: "9", Name: "Game", Slug: slug},
		})
	}

	return out
}

// TestAScanAsksTwitchOnceForTwentyChannels pins the cost of the check a scan
// spends most of its time on. One channel used to cost one request, so the 25
// channels of this scan cost 25; they now travel twenty per request, which is
// two. The channels are allow-list channels, because a directory channel comes
// through the drops filter and needs no check.
func TestAScanAsksTwitchOnceForTwentyChannels(t *testing.T) {
	t.Parallel()

	const channels = 25

	logins := make(map[string]string, channels)
	campaigns := make([]Campaign, 0, channels)

	for index := range channels {
		id := fmt.Sprintf("campaign-%d", index)
		login := fmt.Sprintf("channel-%d", index)

		logins[login] = id

		campaign := testCampaign(id, "Game", 60*time.Minute, 30, 0)
		campaign.AllowChannels = []Channel{{ID: id, Login: login, DisplayName: login, ACL: true}}

		campaigns = append(campaigns, campaign)
	}

	handler, checks := aclServer(t, logins, func(channelID string) string {
		return dropsPaying(channelID, channelID)
	})

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	// The request count is the subject, not the rate: the limiter at the
	// shipped 5 per second would spend seconds on 25 stream checks.
	client.limiter = NewLimiter(1000)

	engine := NewEngine(EngineOptions{Settings: Settings{AvailableDropsCheck: true}})
	engine.client = client

	engine.gatherChannels(context.Background(), client, campaigns)

	if got := checks.Load(); got != 2 {
		t.Fatalf("available drops requests = %d, want 2 for %d channels", got, channels)
	}

	// A smaller count is only an improvement when every channel still arrives.
	if got := len(engine.channels); got != channels {
		t.Fatalf("tracked channels = %d, want %d", got, channels)
	}
}

// TestAScanAsksTwitchConcurrently checks the other half of a scan's cost: its
// requests travel at once. A scan used to walk its games one request after
// another, so every round trip was spent alone and a refresh of fourteen
// requests took ten seconds; the answers must still fill the tracked set, in
// whatever order they arrive.
func TestAScanAsksTwitchConcurrently(t *testing.T) {
	t.Parallel()

	const games = 6

	var (
		mu       sync.Mutex
		inFlight int
		peak     int
	)

	directory := directoryHandler(t, 50*time.Millisecond)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		inFlight++
		peak = max(peak, inFlight)
		mu.Unlock()

		directory.ServeHTTP(w, r)

		mu.Lock()
		inFlight--
		mu.Unlock()
	}))
	t.Cleanup(server.Close)

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	// The concurrency is the subject, not the rate: the shipped limiter would
	// spend a second of the test's time spacing the requests.
	client.limiter = NewLimiter(1000)

	engine := NewEngine(EngineOptions{})
	engine.client = client

	engine.gatherChannels(context.Background(), client, gameScanCampaigns(games))

	mu.Lock()
	got := peak
	mu.Unlock()

	if got < 2 {
		t.Fatalf("requests in flight at once = %d, want the scan to ask Twitch about more than one game at a time", got)
	}

	// A shorter scan is only an improvement when every answer still arrives.
	if got := len(engine.channels); got != games {
		t.Fatalf("tracked channels = %d, want the %d the directories named", got, games)
	}
}

// TestTheScanKeepsTwitchUnderTheRateLimit checks that asking at once does not
// mean asking faster. Every request of a scan still waits for the client's
// limiter, so the requests of one scan reach Twitch one interval apart however
// many the scan keeps in flight, and the rate rule 7 names still holds.
func TestTheScanKeepsTwitchUnderTheRateLimit(t *testing.T) {
	t.Parallel()

	const games = 6

	server := httptest.NewServer(directoryHandler(t, 20*time.Millisecond))
	t.Cleanup(server.Close)

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	// The client ships with the limiter rule 7 names, and that one is the subject.
	interval := client.limiter.interval

	engine := NewEngine(EngineOptions{})
	engine.client = client

	started := time.Now()
	engine.gatherChannels(context.Background(), client, gameScanCampaigns(games))
	elapsed := time.Since(started)

	// Six requests take five slots of one interval each. Scheduling slack only
	// makes the scan longer, so the assertion allows a tenth of it away.
	if want := time.Duration(games-1) * interval * 9 / 10; elapsed < want {
		t.Fatalf("scan of %d games took %s, want at least %s: the requests did not wait for the limiter", games, elapsed, want)
	}

	if got := len(engine.channels); got != games {
		t.Fatalf("tracked channels = %d, want %d", got, games)
	}
}

// TestTheAvailableDropsCheckFiltersChannels checks the half the check still
// decides. An allow-list channel is not from a drops filtered directory, so the
// answer is what says whether the campaign can be earned there: the channel that
// names it stays, and the one that names another campaign does not.
func TestTheAvailableDropsCheckFiltersChannels(t *testing.T) {
	t.Parallel()

	handler, checks := aclServer(t, map[string]string{"busy": "1", "quiet": "2"}, func(channelID string) string {
		if channelID == "1" {
			return dropsPaying(channelID, "campaign-1")
		}

		return dropsPaying(channelID, "campaign-2")
	})

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	client.limiter = NewLimiter(1000)

	engine := NewEngine(EngineOptions{Settings: Settings{
		PriorityMode:        PriorityEndingSoonest,
		AvailableDropsCheck: true,
	}})
	engine.client = client

	engine.gatherChannels(context.Background(), client, []Campaign{aclCampaign("campaign-1", "busy", "quiet")})

	if len(engine.channels) != 1 {
		t.Fatalf("tracked channels = %v, want only the channel that names the campaign", engine.channels)
	}

	if got, ok := engine.channels["1"]; !ok || got.Login != "busy" {
		t.Fatalf("tracked channels = %v, want the paying channel", engine.channels)
	}

	if checks.Load() != 1 {
		t.Fatalf("available drops requests = %d, want both checks in one request", checks.Load())
	}
}

// TestAChannelThatFailsTheCheckDoesNotEmptyTheScan checks one refused channel
// costs the scan nothing. A refused request is not an answer that says "nothing",
// so the channel keeps its place, and the log names it instead of reporting it
// as a channel that pays out nothing.
func TestAChannelThatFailsTheCheckDoesNotEmptyTheScan(t *testing.T) {
	t.Parallel()

	handler, checks := aclServer(t, map[string]string{"one": "1", "two": "2", "three": "3"}, func(channelID string) string {
		if channelID == "2" {
			// Twitch refused this operation, not the request.
			return `{"errors": [{"message": "invalid channel id"}]}`
		}

		return dropsPaying(channelID, "campaign-1")
	})

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	client.limiter = NewLimiter(1000)

	engine := NewEngine(EngineOptions{Settings: Settings{
		AvailableDropsCheck: true,
	}})
	engine.client = client

	engine.gatherChannels(context.Background(), client, []Campaign{aclCampaign("campaign-1", "one", "two", "three")})

	if checks.Load() != 1 {
		t.Fatalf("available drops requests = %d, want the three checks in one request", checks.Load())
	}

	if got := len(engine.channels); got != 3 {
		t.Fatalf("tracked channels = %d, want all three: a refused answer is not a refusal to pay", got)
	}

	named := false
	for _, entry := range engine.log.Entries(0, 0) {
		if entry.Level == LevelWarn && strings.Contains(entry.Message, "two") {
			named = true
		}
	}

	if !named {
		t.Fatal("the channel Twitch refused is not named in a warning")
	}
}

// TestTheScanSkipsWhatCannotStartWithinTheHour checks the scope of a channel
// scan. A campaign that cannot pass a minute of watch inside the hour costs a
// directory walk and can earn nothing, so the scan leaves it out; the ranking and
// the selected campaign keep every earnable campaign, because a campaign outside
// the scan is still a campaign the dashboard shows and the pick may choose.
func TestTheScanSkipsWhatCannotStartWithinTheHour(t *testing.T) {
	t.Parallel()

	now := time.Now()

	live := testCampaign("live", "Live Game", 4*time.Hour, 60, 0)

	later := testCampaign("later", "Later Game", 8*time.Hour, 60, 0)
	later.StartsAt = now.Add(3 * time.Hour)
	later.Drops[0].StartsAt = now.Add(3 * time.Hour)
	later.Drops[0].EndsAt = now.Add(6 * time.Hour)

	if !live.CanProgressWithin(now, now.Add(scanWindow)) {
		t.Fatal("a campaign that can be watched now is outside the scan window")
	}

	if later.CanProgressWithin(now, now.Add(scanWindow)) {
		t.Fatal("a campaign whose drops start three hours out is inside the scan window")
	}

	// The same list a refresh hands the scan: only the campaign that can progress
	// survives, and it is the only game whose directory is asked.
	var (
		mu          sync.Mutex
		directories []string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		if strings.Contains(string(body), "DropsHighlightService_AvailableDrops") {
			_, _ = w.Write([]byte(dropsEntries(body, func(channelID string) string {
				return dropsPaying(channelID, "live")
			})))

			return
		}

		match := slugPattern.FindStringSubmatch(string(body))

		mu.Lock()
		directories = append(directories, match[1])
		mu.Unlock()

		_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": [
			{"node": {"broadcaster": {"id": "1", "login": "channel", "displayName": "Channel"}, "viewersCount": 100,
				"game": {"id": "9", "name": "Game", "slug": "` + match[1] + `"}}}
		]}}}}]`))
	}))
	t.Cleanup(server.Close)

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	client.limiter = NewLimiter(1000)

	engine := NewEngine(EngineOptions{})
	engine.client = client

	engine.gatherChannels(context.Background(), client, campaignsWithin([]Campaign{live, later}, now, scanWindow))

	mu.Lock()
	asked := append([]string(nil), directories...)
	mu.Unlock()

	if len(asked) != 1 || asked[0] != "slug-live" {
		t.Fatalf("directories asked = %v, want only the game that can be watched now", asked)
	}

	if got := len(engine.channels); got != 1 {
		t.Fatalf("tracked channels = %d, want the one the scan found", got)
	}
}

// TestTheScanScopeLeavesTheRankingAlone checks the other half of the scan
// window: a refresh narrows what it scans, not what it ranks. The dashboard keeps
// every campaign Twitch listed, the selected campaign is the one the ranking
// chose, and only the game that can be watched now costs a directory walk.
func TestTheScanScopeLeavesTheRankingAlone(t *testing.T) {
	t.Parallel()

	now := time.Now()

	detail := func(id, game, slug string, start, end, dropStart, dropEnd time.Time) string {
		return fmt.Sprintf(`{"user": {"dropCampaign": {
			"id": %q, "name": %q, "startAt": %q, "endAt": %q,
			"game": {"id": "9", "displayName": %q, "slug": %q},
			"self": {"isAccountConnected": true},
			"timeBasedDrops": [{
				"id": %q, "name": "Drop", "startAt": %q, "endAt": %q, "requiredMinutesWatched": 60,
				"benefitEdges": [{"benefit": {"id": %q, "name": "Reward", "distributionType": "DIRECT_ENTITLEMENT"}}]
			}]
		}}}`,
			id, game, start.Format(time.RFC3339), end.Format(time.RFC3339), game, slug,
			id+"-drop", dropStart.Format(time.RFC3339), dropEnd.Format(time.RFC3339), id+"-benefit")
	}

	details := map[string]string{
		"live":  detail("live", "Live Game", "slug-live", now.Add(-time.Hour), now.Add(4*time.Hour), now.Add(-time.Hour), now.Add(4*time.Hour)),
		"later": detail("later", "Later Game", "slug-later", now.Add(3*time.Hour), now.Add(8*time.Hour), now.Add(3*time.Hour), now.Add(6*time.Hour)),
	}

	var (
		mu          sync.Mutex
		directories []string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		text := string(body)

		switch {
		case strings.Contains(text, "DropCampaignDetails"):
			// One refresh sends the details of both campaigns in one batch.
			entries := make([]string, 0, len(details))
			for _, match := range dropIDPattern.FindAllStringSubmatch(text, -1) {
				entries = append(entries, `{"data": `+details[match[1]]+`}`)
			}

			_, _ = w.Write([]byte("[" + strings.Join(entries, ",") + "]"))
		case strings.Contains(text, "ViewerDropsDashboard"):
			_, _ = w.Write([]byte(`[{"data": {"currentUser": {"dropCampaigns": [
				{"id": "live", "status": "ACTIVE"}, {"id": "later", "status": "UPCOMING"}
			]}}}]`))
		case strings.Contains(text, "Inventory"):
			_, _ = w.Write([]byte(`[{"data": {"currentUser": {"inventory": {"dropCampaignsInProgress": []}}}}]`))
		default:
			match := slugPattern.FindStringSubmatch(text)

			mu.Lock()
			directories = append(directories, match[1])
			mu.Unlock()

			_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": [
				{"node": {"broadcaster": {"id": "1", "login": "channel", "displayName": "Channel"}, "viewersCount": 100,
					"game": {"id": "9", "name": "Game", "slug": "` + match[1] + `"}}}
			]}}}}]`))
		}
	}))
	t.Cleanup(server.Close)

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	client.limiter = NewLimiter(1000)

	engine := NewEngine(EngineOptions{})
	engine.client = client

	if err := engine.refresh(context.Background(), client); err != nil {
		t.Fatalf("refresh() error = %v", err)
	}

	if len(engine.campaigns) != 2 {
		t.Fatalf("campaigns = %d, want both the dashboard listed", len(engine.campaigns))
	}

	if len(engine.ranked) != 1 || engine.ranked[0].ID != "live" {
		t.Fatalf("ranked = %v, want only the campaign that can be earned now", engine.ranked)
	}

	if engine.campaign == nil || engine.campaign.ID != "live" {
		t.Fatalf("campaign = %v, want the campaign the ranking chose", engine.campaign)
	}

	mu.Lock()
	asked := append([]string(nil), directories...)
	mu.Unlock()

	if len(asked) != 1 || asked[0] != "slug-live" {
		t.Fatalf("directories asked = %v, want only the game that can be watched now", asked)
	}
}

// TestADirectoryChannelIsNotJudgedByTheAnswers guards the exact shape of the
// bug that cost an event drop. The scan of a campaign without an allow list came
// through its game's directory, which already carries the drops filter, and
// Twitch does not name an event campaign per channel: the answers said another
// campaign or nothing, and every channel was dropped. The answers are present
// here, so this test cannot pass by having asked nothing.
func TestADirectoryChannelIsNotJudgedByTheAnswers(t *testing.T) {
	t.Parallel()

	engine := NewEngine(EngineOptions{Settings: Settings{AvailableDropsCheck: true}})

	scan := newScanCache()
	scan.available["1"] = []string{"other-campaign"}
	scan.available["2"] = []string{}

	campaign := testCampaign("campaign-1", "Game", 60*time.Minute, 30, 0)

	kept := engine.filterPaying(campaign, []Channel{{ID: "1"}, {ID: "2"}}, scan, []Campaign{campaign})

	if len(kept) != 2 {
		t.Fatalf("kept = %d channel(s), want both: the directory answer is the drops filter", len(kept))
	}
}

// TestACampaignWithNoChannelIsNamedInAWarning guards the line that was missing
// when an event campaign was filtered out of every scan. One empty scan is a
// moment and says nothing; a campaign still stranded after the next one is news,
// and the warning names the campaign, the reason, and the streak.
func TestACampaignWithNoChannelIsNamedInAWarning(t *testing.T) {
	t.Parallel()

	campaign := testCampaign("campaign-1", "Event Game", 60*time.Minute, 30, 0)
	entry := []campaignScan{{campaign: campaign}}
	nothing := map[string]Channel{}

	count := func(engine *Engine, reason string) int {
		total := 0

		for _, line := range engine.log.Entries(0, 0) {
			if line.Level == LevelWarn && strings.Contains(line.Message, reason) {
				total++
			}
		}

		return total
	}

	engine := NewEngine(EngineOptions{})

	engine.logUnwatchableCampaigns([]Campaign{campaign}, entry, nothing)

	if got := count(engine, "the directory named none"); got != 0 {
		t.Fatalf("one empty scan wrote %d warning(s), want none: a moment is not news", got)
	}

	engine.logUnwatchableCampaigns([]Campaign{campaign}, entry, nothing)

	if got := count(engine, "the directory named none"); got != 1 {
		t.Fatalf("two empty scans wrote %d warning(s), want one", got)
	}

	// A channel ends the streak, so the next empty scan is a moment again.
	engine.logUnwatchableCampaigns(
		[]Campaign{campaign},
		[]campaignScan{{campaign: campaign, channels: []Channel{{ID: "1"}}}},
		map[string]Channel{"1": {ID: "1"}},
	)
	engine.logUnwatchableCampaigns([]Campaign{campaign}, entry, nothing)

	if got := count(engine, "the directory named none"); got != 1 {
		t.Fatalf("warnings = %d, want the streak to start over", got)
	}

	// The reason names the stage that failed. A white-listed campaign asks about
	// its own channels and never asks the directory; one whose channels were
	// found and then dropped lost them to the check.
	whiteListed := testCampaign("campaign-2", "Allow List Game", 60*time.Minute, 30, 0)
	whiteListed.AllowChannels = []Channel{{ID: "1", Login: "one"}}

	engine = NewEngine(EngineOptions{})
	engine.logUnwatchableCampaigns([]Campaign{whiteListed}, []campaignScan{{campaign: whiteListed}}, nothing)
	engine.logUnwatchableCampaigns([]Campaign{whiteListed}, []campaignScan{{campaign: whiteListed}}, nothing)

	if got := count(engine, "white-listed channel(s) were live"); got != 1 {
		t.Fatalf("white-list warning = %d, want one naming the white list", got)
	}

	// The line names how much of the list was asked about, so a list cut to one
	// batch cannot read like a list that was offline from end to end.
	if got := count(engine, "none of the 1 white-listed channel(s) were live"); got != 1 {
		t.Fatalf("white-list warning = %d, want the size it asked about", got)
	}

	long := make([]string, 0, allowListLimit+5)
	for index := 0; index < allowListLimit+5; index++ {
		long = append(long, fmt.Sprintf("login-%d", index))
	}

	cut := fmt.Sprintf("none of the first %d of %d white-listed channel(s) were live", allowListLimit, allowListLimit+5)
	longCampaign := aclCampaign("campaign-3", long...)

	engine = NewEngine(EngineOptions{})
	engine.logUnwatchableCampaigns([]Campaign{longCampaign}, []campaignScan{{campaign: longCampaign}}, nothing)
	engine.logUnwatchableCampaigns([]Campaign{longCampaign}, []campaignScan{{campaign: longCampaign}}, nothing)

	if got := count(engine, cut); got != 1 {
		t.Fatalf("long white-list warning = %d, want one naming the size it asked about", got)
	}

	engine = NewEngine(EngineOptions{})
	dropped := []campaignScan{{campaign: whiteListed, channels: []Channel{{ID: "1"}}}}

	engine.logUnwatchableCampaigns([]Campaign{whiteListed}, dropped, nothing)
	engine.logUnwatchableCampaigns([]Campaign{whiteListed}, dropped, nothing)

	if got := count(engine, "the available drops check removed them"); got != 1 {
		t.Fatalf("check warning = %d, want one naming the available drops check", got)
	}
}

// TestAnAllowListCampaignIsWatchedOnlyOnItsOwnChannels guards the other half of
// the white list. The directory is a wider net than the allow-list request, so
// it can find a channel the list names that the request did not reach; a channel
// the list does not name earns nothing, and watching it would leave the
// dashboard claiming a campaign that cannot progress.
func TestAnAllowListCampaignIsWatchedOnlyOnItsOwnChannels(t *testing.T) {
	t.Parallel()

	newServer := func(stranger bool) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)

			if strings.Contains(string(body), "VideoPlayerStreamInfoOverlayChannel") {
				// None of the white-listed channels is live.
				_, _ = w.Write([]byte(`[{"data": {"user": null}}]`))

				return
			}

			id, login := "1", "allowed"
			if stranger {
				id, login = "99", "stranger"
			}

			_, _ = w.Write([]byte(`[{"data": {"game": {"streams": {"edges": [
				{"node": {"broadcaster": {"id": "` + id + `", "login": "` + login + `", "displayName": "` + login + `"},
				 "viewersCount": 50, "game": {"id": "9", "name": "Game", "slug": "game"}}}
			]}}}}]`))
		}))
	}

	pick := func(stranger bool) *Channel {
		server := newServer(stranger)
		t.Cleanup(server.Close)

		client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
		client.gqlURL = server.URL
		client.limiter = NewLimiter(1000)

		engine := NewEngine(EngineOptions{})
		engine.client = client

		campaign := testCampaign("campaign-1", "Game", 60*time.Minute, 30, 0)
		campaign.AllowChannels = []Channel{{ID: "1", Login: "allowed", DisplayName: "allowed", ACL: true}}

		channel, err := engine.pickChannel(context.Background(), client, campaign, newScanCache())
		if err != nil {
			t.Fatalf("pickChannel() error = %v", err)
		}

		return channel
	}

	if channel := pick(true); channel != nil {
		t.Fatalf("channel = %s, want none: the white list does not name it", channel.Login)
	}

	channel := pick(false)
	if channel == nil || channel.Login != "allowed" || !channel.ACL {
		t.Fatalf("channel = %+v, want the white-listed one marked as such", channel)
	}
}

// TestALiveChannelAtTheEndOfTheAllowList guards the size of the ask a campaign
// that names its channels pays: one batch of them, not the first few.
//
// A scan used to ask about four of a campaign's channels and a pick about six,
// so a campaign whose only channel on air stood behind that cut read as
// stranded: the drop sat at the minutes it had while the log said the white
// list was offline, and nothing named the channels nobody asked about.
func TestALiveChannelAtTheEndOfTheAllowList(t *testing.T) {
	t.Parallel()

	// The eleventh login is the only one on air, which both cuts sat well behind.
	logins := make([]string, 0, 12)
	for index := 1; index <= 12; index++ {
		logins = append(logins, fmt.Sprintf("channel-%d", index))
	}

	handler, _ := aclServer(t, map[string]string{"channel-11": "11"}, func(string) string { return "" })

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	client.limiter = NewLimiter(1000)

	engine := NewEngine(EngineOptions{})
	engine.client = client

	campaign := aclCampaign("campaign-1", logins...)

	engine.gatherChannels(context.Background(), client, []Campaign{campaign})

	if len(engine.channels) != 1 {
		t.Fatalf("tracked channels = %d, want the one the allow list names on air", len(engine.channels))
	}

	if _, ok := engine.channels["11"]; !ok {
		t.Fatalf("tracked channels = %+v, want the one the allow list names on air", engine.channels)
	}

	channel, err := engine.pickChannel(context.Background(), client, campaign, newScanCache())
	if err != nil {
		t.Fatalf("pickChannel() error = %v", err)
	}

	if channel == nil || channel.Login != "channel-11" {
		t.Fatalf("channel = %+v, want the white-listed channel on air", channel)
	}
}
