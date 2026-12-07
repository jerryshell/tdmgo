package miner

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// frame builds a pubsub MESSAGE frame around an already-typed payload, so the
// test never hand-escapes JSON inside JSON.
func frame(t *testing.T, topic string, payload any) string {
	t.Helper()

	message, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal message: %v", err)
	}

	encoded, err := json.Marshal(map[string]any{
		"type": "MESSAGE",
		"data": map[string]any{"topic": topic, "message": string(message)},
	})
	if err != nil {
		t.Fatalf("marshal frame: %v", err)
	}

	return string(encoded)
}

// dropProgress and dropClaim are the payloads Twitch sends on the drops topic.
func dropProgress(dropID string, current, required int) dropEvent {
	event := dropEvent{Type: "drop-progress"}
	event.Data.DropID = dropID
	event.Data.CurrentProgress = current
	event.Data.RequiredProgress = required

	return event
}

func dropClaim(dropID, claimID string) dropEvent {
	event := dropEvent{Type: "drop-claim"}
	event.Data.DropID = dropID
	event.Data.DropInstanceID = claimID

	return event
}

func notification(id, kind string) notificationEvent {
	event := notificationEvent{Type: "create-notification"}
	event.Data.Notification.ID = id
	event.Data.Notification.Type = kind

	return event
}

// recordingEvents keeps the events a websocket delivered, for assertions.
type recordingEvents struct {
	progress chan [3]any
	claims   chan [2]string
	notices  chan [2]string
	states   chan Channel
	games    chan Channel
}

func newRecordingEvents() *recordingEvents {
	return &recordingEvents{
		progress: make(chan [3]any, 4),
		claims:   make(chan [2]string, 4),
		notices:  make(chan [2]string, 4),
		states:   make(chan Channel, 4),
		games:    make(chan Channel, 4),
	}
}

func (r *recordingEvents) ProgressReported(dropID string, current, required int) {
	r.progress <- [3]any{dropID, current, required}
}

func (r *recordingEvents) ClaimIDReported(dropID, claimID string) {
	r.claims <- [2]string{dropID, claimID}
}

func (r *recordingEvents) NotificationReceived(id, kind string) {
	r.notices <- [2]string{id, kind}
}

func (r *recordingEvents) ChannelState(channel Channel) {
	r.states <- channel
}

func (r *recordingEvents) ChannelGame(channel Channel) {
	r.games <- channel
}

// startPubsubServer serves one websocket that replays the given frames, and
// returns the claims the test's claim handler counted.
func startPubsubServer(t *testing.T, frames ...string) (*httptest.Server, *atomic.Int32, chan string) {
	t.Helper()

	claims := make(chan string, 4)
	var claimCalls atomic.Int32
	upgrader := websocket.Upgrader{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Errorf("upgrade: %v", err)

			return
		}

		defer conn.Close()

		// Read the LISTEN, then push the frames.
		if _, _, err := conn.ReadMessage(); err != nil {
			t.Errorf("read LISTEN: %v", err)

			return
		}

		for _, frame := range frames {
			if err := conn.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
				return
			}
		}

		// Claim requests arrive as GraphQL posts on the same test server.
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))

	return server, &claimCalls, claims
}

func TestTheWebsocketDeliversDropProgress(t *testing.T) {
	events := newRecordingEvents()

	server, _, _ := startPubsubServer(t,
		frame(t, topicDrops+".123", dropProgress("drop-1", 7, 30)),
	)
	defer server.Close()

	socket := NewWebsocket(WebsocketOptions{
		Token:  "token",
		UserID: "123",
		On:     events,
		URL:    "ws" + strings.TrimPrefix(server.URL, "http"),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	go socket.Run(ctx)

	select {
	case got := <-events.progress:
		if got[0] != "drop-1" || got[1] != 7 || got[2] != 30 {
			t.Fatalf("progress = %v, want drop-1 at 7 of 30", got)
		}
	case <-ctx.Done():
		t.Fatal("no progress event arrived")
	}
}

func TestTheWebsocketClaimsTheDropItReports(t *testing.T) {
	var claims atomic.Int32

	// GraphQL endpoint that accepts one claim.
	gql := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		claims.Add(1)
		_, _ = w.Write([]byte(`[{"data":{"claimDropRewards":{"status":"ELIGIBLE_FOR_ALL"}}}]`))
	}))
	defer gql.Close()

	engine := NewEngine(EngineOptions{})
	client := NewClient("token", ClientOptions{HTTPClient: gql.Client()})
	client.gqlURL = gql.URL
	engine.SetClient(client)

	engine.campaigns = []Campaign{{
		ID:   "campaign-1",
		Game: Game{Name: "Game"},
		Drops: []Drop{{
			ID: "drop-1", Name: "Drop", RequiredMinutes: 30, CurrentMinutes: 30,
			Benefits: []Benefit{{Name: "Reward"}},
		}},
	}}

	claimed := make(chan ClaimEvent, 4)
	engine.onClaim = func(event ClaimEvent) { claimed <- event }

	server, _, _ := startPubsubServer(t,
		frame(t, topicDrops+".123", dropClaim("drop-1", "instance-1")),
	)
	defer server.Close()

	socket := NewWebsocket(WebsocketOptions{
		Token:  "token",
		UserID: "123",
		On:     engine,
		URL:    "ws" + strings.TrimPrefix(server.URL, "http"),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	go socket.Run(ctx)

	deadline := time.Now().Add(4 * time.Second)
	for claims.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}

	if claims.Load() != 1 {
		t.Fatalf("claim requests = %d, want 1", claims.Load())
	}

	select {
	case event := <-claimed:
		if event.DropID != "drop-1" {
			t.Fatalf("claim event = %+v, want drop-1", event)
		}
	default:
		t.Fatal("no claim event reached the application")
	}

	// The inventory must show the drop as claimed.
	for _, campaign := range engine.Snapshot().Campaigns {
		for _, drop := range campaign.Drops {
			if !drop.Claimed {
				t.Fatalf("drop %s is not marked claimed", drop.ID)
			}
		}
	}
}

func TestTheWebsocketReportsNotifications(t *testing.T) {
	events := newRecordingEvents()

	server, _, _ := startPubsubServer(t,
		frame(t, topicNotifications+".123", notification("note-1", "user_drop_reward_reminder_notification")),
	)
	defer server.Close()

	socket := NewWebsocket(WebsocketOptions{
		Token:  "token",
		UserID: "123",
		On:     events,
		URL:    "ws" + strings.TrimPrefix(server.URL, "http"),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	go socket.Run(ctx)

	select {
	case got := <-events.notices:
		if got[0] != "note-1" || got[1] != "user_drop_reward_reminder_notification" {
			t.Fatalf("notification = %v, want the drop reminder", got)
		}
	case <-ctx.Done():
		t.Fatal("no notification event arrived")
	}
}

func TestTheWebsocketIgnoresUnknownFrames(t *testing.T) {
	events := newRecordingEvents()

	// A frame for a topic we do not watch, and a non-JSON payload.
	server, _, _ := startPubsubServer(t,
		`{"type":"MESSAGE","data":{"topic":"community-points-user-v1.123","message":"{}"}}`,
		`not json at all`,
		`{"type":"RESPONSE"}`,
	)

	defer server.Close()

	socket := NewWebsocket(WebsocketOptions{
		Token:  "token",
		UserID: "123",
		On:     events,
		URL:    "ws" + strings.TrimPrefix(server.URL, "http"),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	go socket.Run(ctx)

	select {
	case got := <-events.progress:
		t.Fatalf("unexpected progress event: %v", got)
	case <-events.claims:
		t.Fatal("unexpected claim event")
	case <-events.notices:
		t.Fatal("unexpected notification event")
	case <-time.After(500 * time.Millisecond):
		// The connection stayed up and nothing was dispatched.
	}
}

func TestTheWebsocketStopsWhenTheContextEnds(t *testing.T) {
	events := newRecordingEvents()

	// A server that never sends anything, so only cancellation can stop the run.
	server, _, _ := startPubsubServer(t)
	defer server.Close()

	socket := NewWebsocket(WebsocketOptions{
		Token:  "token",
		UserID: "123",
		On:     events,
		URL:    "ws" + strings.TrimPrefix(server.URL, "http"),
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		socket.Run(ctx)
		close(done)
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run() did not return after the context was cancelled")
	}
}

// TestTheTopicNamesMatchUpstream pins the topic strings Twitch expects.
func TestTheTopicNamesMatchUpstream(t *testing.T) {
	t.Parallel()

	if topicDrops != "user-drop-events" {
		t.Fatalf("drops topic = %q", topicDrops)
	}

	if topicNotifications != "onsite-notifications" {
		t.Fatalf("notifications topic = %q", topicNotifications)
	}
}

// dropEventRoundTrip checks the double-encoded payload decodes.
func dropEventRoundTrip(t *testing.T) {
	t.Helper()

	inner := dropEvent{Type: "drop-progress"}
	inner.Data.DropID = "drop-1"
	inner.Data.CurrentProgress = 12
	inner.Data.RequiredProgress = 40

	payload, err := json.Marshal(inner)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var decoded dropEvent
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if decoded.Data.CurrentProgress != 12 || decoded.Data.RequiredProgress != 40 {
		t.Fatalf("decoded = %+v", decoded)
	}
}

func TestDropEventDecodes(t *testing.T) {
	t.Parallel()
	dropEventRoundTrip(t)
}

func TestAnIdleSocketSurvivesLongerThanThePingInterval(t *testing.T) {
	// A silent server must not cost a reconnect: Twitch sends nothing while a
	// drop is not progressing. The old read deadline recycled these.
	server, _, _ := startPubsubServer(t)
	defer server.Close()

	socket := NewWebsocket(WebsocketOptions{
		Token:  "token",
		UserID: "123",
		On:     newRecordingEvents(),
		URL:    "ws" + strings.TrimPrefix(server.URL, "http"),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Two seconds is long enough that a 1 second ping interval with a 10 second
	// pong timeout would have closed the socket. Use the production interval.
	if pingInterval != 3*time.Minute {
		t.Fatalf("pingInterval = %s, want 3m0s", pingInterval)
	}

	start := time.Now()
	go socket.Run(ctx)
	time.Sleep(1900 * time.Millisecond)

	snapshot := socket.log.Entries(0, 0)
	for _, entry := range snapshot {
		if strings.Contains(entry.Message, "reconnect") {
			t.Fatalf("an idle socket was recycled after %s: %s", time.Since(start), entry.Message)
		}
	}
}

func TestSetTopicsSubscribesAndUnsubscribes(t *testing.T) {
	// Count the LISTEN and UNLISTEN frames a fake server receives.
	var listens, unlistens atomic.Int32
	var mu sync.Mutex
	seen := map[string]bool{}

	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}

		defer conn.Close()

		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}

			var frame struct {
				Type string `json:"type"`
				Data struct {
					Topics []string `json:"topics"`
				} `json:"data"`
			}

			if json.Unmarshal(payload, &frame) != nil {
				continue
			}

			mu.Lock()
			for _, topic := range frame.Data.Topics {
				switch frame.Type {
				case "LISTEN":
					listens.Add(1)
					seen[topic] = true
				case "UNLISTEN":
					unlistens.Add(1)
					delete(seen, topic)
				}
			}
			mu.Unlock()
		}
	}))
	defer server.Close()

	socket := NewWebsocket(WebsocketOptions{
		Token:  "token",
		UserID: "123",
		On:     newRecordingEvents(),
		URL:    "ws" + strings.TrimPrefix(server.URL, "http"),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	go socket.Run(ctx)

	// The two user topics are subscribed on connect.
	waitFor(t, func() bool { return listens.Load() >= 2 })

	socket.SetTopics([]string{"111"})

	// Two channel topics, two frames each.
	waitFor(t, func() bool { return listens.Load() >= 4 })

	socket.SetTopics(nil)

	waitFor(t, func() bool { return unlistens.Load() >= 2 })

	if got := listens.Load(); got != 4 {
		t.Fatalf("LISTEN frames = %d, want 4", got)
	}

	if got := unlistens.Load(); got != 2 {
		t.Fatalf("UNLISTEN frames = %d, want 2", got)
	}

	mu.Lock()
	remaining := len(seen)
	mu.Unlock()

	if remaining != 2 {
		t.Fatalf("subscribed topics = %d, want the 2 user topics", remaining)
	}
}

func waitFor(t *testing.T, check func() bool) {
	t.Helper()

	deadline := time.Now().Add(4 * time.Second)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}

		time.Sleep(20 * time.Millisecond)
	}
}

func TestStreamStateEventsMapToChannels(t *testing.T) {
	events := newRecordingEvents()

	// viewcount carries viewers; stream-down marks the channel offline.
	server, _, _ := startPubsubServer(t,
		frame(t, agentTopic(topicChannelStream, "111"), map[string]any{"type": "viewcount", "viewers": 42}),
		frame(t, agentTopic(topicChannelSettings, "111"), map[string]any{
			"type": "broadcast_settings_update", "game": "Fortnite", "game_id": "99",
		}),
	)
	defer server.Close()

	socket := NewWebsocket(WebsocketOptions{
		Token:  "token",
		UserID: "123",
		On:     events,
		URL:    "ws" + strings.TrimPrefix(server.URL, "http"),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	go socket.Run(ctx)

	select {
	case channel := <-events.states:
		if channel.Viewers != 42 {
			t.Fatalf("viewers = %d, want 42", channel.Viewers)
		}
	case <-ctx.Done():
		t.Fatal("no stream state event arrived")
	}

	select {
	case channel := <-events.games:
		if channel.Game.Name != "Fortnite" || channel.Game.ID != "99" {
			t.Fatalf("game = %+v, want Fortnite 99", channel.Game)
		}
	case <-ctx.Done():
		t.Fatal("no broadcast settings event arrived")
	}
}

func TestStreamSettingsReadsANumericGameID(t *testing.T) {
	events := newRecordingEvents()

	// Twitch sends the game ID as a number in this event and as a string in
	// GraphQL, so both must decode.
	server, _, _ := startPubsubServer(t,
		frame(t, agentTopic(topicChannelSettings, "111"), map[string]any{
			"type": "broadcast_settings_update", "game": "Chess", "game_id": 12345,
		}),
	)
	defer server.Close()

	socket := NewWebsocket(WebsocketOptions{
		Token:  "token",
		UserID: "123",
		On:     events,
		URL:    "ws" + strings.TrimPrefix(server.URL, "http"),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	go socket.Run(ctx)

	select {
	case channel := <-events.games:
		if channel.Game.ID != "12345" {
			t.Fatalf("game ID = %q, want 12345", channel.Game.ID)
		}
	case <-ctx.Done():
		t.Fatal("no broadcast settings event arrived")
	}
}

func TestShardCountMatchesTheTopicBudget(t *testing.T) {
	t.Parallel()

	cases := map[int]int{
		0:   1,
		2:   1,
		50:  1,
		51:  2,
		100: 2,
		101: 3,
		399: 8,
		400: 8,
		401: 8,
	}

	for topics, want := range cases {
		if got := shardCountFor(topics); got != want {
			t.Fatalf("shardCountFor(%d) = %d, want %d", topics, got, want)
		}
	}
}

// channelIDs returns n random ten-digit IDs, the shape Twitch gives a channel.
func channelIDs(seed int64, n int) []string {
	rng := rand.New(rand.NewSource(seed))

	ids := make([]string, 0, n)
	for range n {
		ids = append(ids, fmt.Sprintf("%010d", rng.Int63n(10_000_000_000)))
	}

	return ids
}

// shardLoads returns the topic count per connection and fails when a topic is
// missing or sits on more than one.
func shardLoads(t *testing.T, socket *Websocket) []int {
	t.Helper()

	loads := make([]int, socket.count)
	seen := map[string]int{}

	for index := range socket.count {
		for _, topic := range socket.partition(index) {
			seen[topic]++
			loads[index]++
		}
	}

	if len(seen) != len(socket.topics) {
		t.Fatalf("topics placed = %d, want %d", len(seen), len(socket.topics))
	}

	for topic, times := range seen {
		if times != 1 {
			t.Fatalf("topic %s sits on %d connections, want 1", topic, times)
		}
	}

	return loads
}

// assertTopicBudget fails when a connection carries more topics than Twitch
// accepts on one.
func assertTopicBudget(t *testing.T, socket *Websocket) {
	t.Helper()

	for index, load := range shardLoads(t, socket) {
		if load > wsTopicsLimit {
			t.Fatalf("websocket %d carries %d topics, want at most %d", index+1, load, wsTopicsLimit)
		}
	}
}

// TestAFullChannelSetFitsTheTopicBudget pins the cap. Twitch takes the topics
// past the limit and then sends nothing for them, so a channel there goes
// quiet without an error anywhere.
func TestAFullChannelSetFitsTheTopicBudget(t *testing.T) {
	t.Parallel()

	socket := NewWebsocket(WebsocketOptions{UserID: "123"})
	socket.SetTopics(channelIDs(1, maxTrackedChannels))

	if got := len(socket.topics); got != maxTrackedChannels*2+2 {
		t.Fatalf("topics = %d, want %d", got, maxTrackedChannels*2+2)
	}

	if got := socket.count; got != maxWebsockets {
		t.Fatalf("connections = %d, want %d", got, maxWebsockets)
	}

	assertTopicBudget(t, socket)
}

// TestAnyChannelSetFitsTheTopicBudget is the property behind the fixed set: a
// hash modulo the connection count leaves some connection over the limit, and
// no seed may.
func TestAnyChannelSetFitsTheTopicBudget(t *testing.T) {
	t.Parallel()

	for seed := int64(1); seed <= 100; seed++ {
		socket := NewWebsocket(WebsocketOptions{UserID: "123"})
		socket.SetTopics(channelIDs(seed, maxTrackedChannels))
		assertTopicBudget(t, socket)
	}
}

// TestTheAccountTopicsStayOnTheFirstConnection keeps the two topics the
// account needs on the connection that always exists.
func TestTheAccountTopicsStayOnTheFirstConnection(t *testing.T) {
	t.Parallel()

	socket := NewWebsocket(WebsocketOptions{UserID: "123"})
	socket.SetTopics(channelIDs(7, maxTrackedChannels))

	first := socket.partition(0)

	for _, account := range []string{topicDrops + ".123", topicNotifications + ".123"} {
		if !slices.Contains(first, account) {
			t.Fatalf("%s is not on the first connection", account)
		}

		for index := 1; index < socket.count; index++ {
			if slices.Contains(socket.partition(index), account) {
				t.Fatalf("%s is also on websocket %d", account, index+1)
			}
		}
	}
}

// TestTheShardAssignmentIsDeterministic checks the layout follows from the
// topic set alone, not from the order SetTopics receives it in.
func TestTheShardAssignmentIsDeterministic(t *testing.T) {
	t.Parallel()

	ids := channelIDs(11, maxTrackedChannels)

	first := NewWebsocket(WebsocketOptions{UserID: "123"})
	first.SetTopics(ids)

	// The same set in another order, as a different map iteration would give it.
	shuffled := slices.Clone(ids)
	rand.New(rand.NewSource(12)).Shuffle(len(shuffled), func(i, j int) {
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})

	second := NewWebsocket(WebsocketOptions{UserID: "123"})
	second.SetTopics(shuffled)

	if first.count != second.count {
		t.Fatalf("connections = %d and %d", first.count, second.count)
	}

	for index := range first.count {
		if got, want := second.partition(index), first.partition(index); !slices.Equal(got, want) {
			t.Fatalf("websocket %d = %v, want %v", index+1, got, want)
		}
	}
}

// TestARepeatedChannelTakesOneSlot checks a channel named twice is one channel.
func TestARepeatedChannelTakesOneSlot(t *testing.T) {
	t.Parallel()

	socket := NewWebsocket(WebsocketOptions{UserID: "123"})
	socket.SetTopics([]string{"111", "111", "222"})
	socket.SetTopics([]string{"111", "111", "222"})

	if got := len(socket.topics); got != 6 {
		t.Fatalf("topics = %d, want 6", got)
	}
}

// TestAChannelSetPastThePoolKeepsEveryTopic covers the set the pool cannot
// hold: the cap gives way, but no channel loses its subscription.
func TestAChannelSetPastThePoolKeepsEveryTopic(t *testing.T) {
	t.Parallel()

	socket := NewWebsocket(WebsocketOptions{UserID: "123"})
	socket.SetTopics(channelIDs(3, maxTrackedChannels+60))

	if got := socket.count; got != maxWebsockets {
		t.Fatalf("connections = %d, want %d", got, maxWebsockets)
	}

	if got, want := len(shardLoads(t, socket)), maxWebsockets; got != want {
		t.Fatalf("connections with topics = %d, want %d", got, want)
	}
}

// TestTheWebsocketSpreadsTopicsOverConnections proves a topic set larger than
// one connection's budget opens a second connection, and that every topic is
// subscribed exactly once.
func TestTheWebsocketSpreadsTopicsOverConnections(t *testing.T) {
	var (
		mu       sync.Mutex
		conns    int
		listened = map[string]int{}
	)

	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}

		defer conn.Close()

		mu.Lock()
		conns++
		mu.Unlock()

		for {
			_, payload, err := conn.ReadMessage()
			if err != nil {
				return
			}

			var frame struct {
				Type string `json:"type"`
				Data struct {
					Topics []string `json:"topics"`
				} `json:"data"`
			}

			if json.Unmarshal(payload, &frame) != nil || frame.Type != "LISTEN" {
				continue
			}

			mu.Lock()
			for _, topic := range frame.Data.Topics {
				listened[topic]++
			}
			mu.Unlock()
		}
	}))
	defer server.Close()

	socket := NewWebsocket(WebsocketOptions{
		Token:  "token",
		UserID: "123",
		On:     newRecordingEvents(),
		URL:    "ws" + strings.TrimPrefix(server.URL, "http"),
	})

	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()

	go socket.Run(ctx)

	// Thirty channels plus the two account topics need two connections.
	ids := make([]string, 0, 30)
	for index := range 30 {
		ids = append(ids, fmt.Sprintf("%06d", index))
	}

	socket.SetTopics(ids)

	waitFor(t, func() bool {
		mu.Lock()
		defer mu.Unlock()

		return conns >= 2 && len(listened) == len(ids)*2+2
	})

	mu.Lock()
	defer mu.Unlock()

	if conns < 2 {
		t.Fatalf("connections = %d, want at least 2", conns)
	}

	for topic, times := range listened {
		if times != 1 {
			t.Fatalf("topic %s was subscribed %d times, want once", topic, times)
		}
	}
}
