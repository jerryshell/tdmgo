package miner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// PubsubURL is Twitch's websocket endpoint.
const PubsubURL = "wss://pubsub-edge.twitch.tv/v1"

// Timing values taken from the upstream miner.
const (
	// pingInterval is how often a PING is sent.
	pingInterval = 3 * time.Minute
	// pongTimeout is how long a PONG may take before the socket is recycled.
	pongTimeout = 10 * time.Second
	// maxReconnectDelay caps the exponential reconnect backoff.
	maxReconnectDelay = 3 * time.Minute
)

// Live topics. A user topic ends with the user ID, a channel topic with the
// channel ID.
const (
	topicDrops           = "user-drop-events"
	topicNotifications   = "onsite-notifications"
	topicChannelStream   = "video-playback-by-id"
	topicChannelSettings = "broadcast-settings-update"
)

// Connection budget. Twitch allows 50 topics per websocket, so the miner opens
// one connection per 50 topics, up to eight.
const (
	maxWebsockets = 8
	wsTopicsLimit = 50
)

// maxTrackedChannels caps how many channels the miner tracks. Every channel
// needs a stream topic and a settings topic, and the account needs its drop and
// notification topics, so a full set fills eight connections exactly.
const maxTrackedChannels = 199

// maxScanCandidates is how many channels one scan collects before it stops, so
// an inventory of thousands of campaigns cannot turn a refresh into a crawl.
// It is larger than the topic pool because the available drops check filters
// the candidates after they are collected: a candidate that is filtered out
// must leave room for the paying channel behind it.
const maxScanCandidates = 4 * maxTrackedChannels

// shardCountFor returns how many connections a topic set needs.
func shardCountFor(topics int) int {
	count := (topics + wsTopicsLimit - 1) / wsTopicsLimit
	if count < 1 {
		count = 1
	}

	if count > maxWebsockets {
		count = maxWebsockets
	}

	return count
}

// LiveEvents receives the events the Twitch websocket delivers. The engine
// implements it.
type LiveEvents interface {
	// ProgressReported carries minutes Twitch counted for a drop.
	ProgressReported(dropID string, current, required int)
	// ClaimIDReported carries the claim ID of a drop that just finished.
	ClaimIDReported(dropID, claimID string)
	// NotificationReceived carries a new on-site notification.
	NotificationReceived(id, kind string)
	// ChannelState carries a channel going online, going offline, or a viewer
	// count change.
	ChannelState(channel Channel)
	// ChannelGame carries the game a channel switched to.
	ChannelGame(channel Channel)
}

// WebsocketOptions configures the live connection.
type WebsocketOptions struct {
	// Token authorizes the subscription. It is never logged.
	Token string
	// UserID selects the user topics to subscribe to.
	UserID string
	// On receives the events. A nil value drops them.
	On LiveEvents
	// Log receives connection logs. A new buffer is used when nil.
	Log *LogBuffer
	// URL overrides the endpoint, for tests.
	URL string
	// Dialer overrides the dialer, for tests.
	Dialer *websocket.Dialer
	// Proxy sends the websocket through a proxy. Empty uses the environment
	// proxy.
	Proxy string
}

// Websocket keeps the live connections to Twitch for drop and channel events.
type Websocket struct {
	opts WebsocketOptions
	log  *LogBuffer

	mu     sync.Mutex
	topics map[string]bool // wanted
	shards map[string]int  // connection each topic belongs to
	count  int             // connections the topics need
	resync chan struct{}   // closed and replaced on every topic change
}

// NewWebsocket returns a websocket for the given account.
func NewWebsocket(opts WebsocketOptions) *Websocket {
	logBuffer := opts.Log
	if logBuffer == nil {
		logBuffer = NewLogBuffer(500)
	}

	socket := &Websocket{
		opts:   opts,
		log:    logBuffer,
		topics: map[string]bool{},
		resync: make(chan struct{}),
	}

	socket.topics[agentTopic(topicDrops, opts.UserID)] = true
	socket.topics[agentTopic(topicNotifications, opts.UserID)] = true
	socket.assign()

	return socket
}

// agentTopic builds "name.id".
func agentTopic(name, id string) string { return name + "." + id }

// SetTopics replaces the channel topics. The user topics stay. Running
// connections pick the change up, and the pool grows or shrinks as needed.
func (w *Websocket) SetTopics(ids []string) {
	w.mu.Lock()
	defer w.mu.Unlock()

	for topic := range w.topics {
		if strings.Contains(topic, topicChannelStream) || strings.Contains(topic, topicChannelSettings) {
			delete(w.topics, topic)
		}
	}

	for _, id := range ids {
		w.topics[agentTopic(topicChannelStream, id)] = true
		w.topics[agentTopic(topicChannelSettings, id)] = true
	}

	w.assign()
	w.notifyLocked()
}

// assign rebuilds the connection count and the topic layout. w.mu is held.
func (w *Websocket) assign() {
	w.count = shardCountFor(len(w.topics))
	w.shards = layout(w.topics, w.count)
}

// layout maps every topic to a connection. The account topics always stay on
// the first connection. A channel topic prefers the connection its hash names,
// so a channel that joins later leaves the others in place, and falls back to
// the next connection with room: Twitch takes the topics past the limit and
// then goes silent on them, so the cap has to hold here.
func layout(topics map[string]bool, count int) map[string]int {
	ordered := keys(topics)
	shards := make(map[string]int, len(ordered))
	loads := make([]int, count)

	for _, topic := range ordered {
		if isAccountTopic(topic) {
			shards[topic] = 0
			loads[0]++
		}
	}

	// Every topic with room at its hash goes there before anything probes, so
	// an overflow topic cannot push another off its home connection.
	var overflow []string

	for _, topic := range ordered {
		if isAccountTopic(topic) {
			continue
		}

		preferred := shardFor(topic, count)
		if loads[preferred] >= wsTopicsLimit {
			overflow = append(overflow, topic)

			continue
		}

		shards[topic] = preferred
		loads[preferred]++
	}

	for _, topic := range overflow {
		preferred := shardFor(topic, count)
		target := preferred

		for offset := 1; offset < count; offset++ {
			candidate := (preferred + offset) % count
			if loads[candidate] < wsTopicsLimit {
				target = candidate

				break
			}
		}

		// A set larger than the pool holds keeps its home: the overflow cannot
		// be avoided, so it stays deterministic.
		shards[topic] = target
		loads[target]++
	}

	return shards
}

// isAccountTopic reports whether a topic belongs to the account instead of a
// channel.
func isAccountTopic(topic string) bool {
	return strings.HasPrefix(topic, topicDrops+".") || strings.HasPrefix(topic, topicNotifications+".")
}

// notifyLocked wakes the pool supervisor and every connection. w.mu is held.
func (w *Websocket) notifyLocked() {
	close(w.resync)
	w.resync = make(chan struct{})
}

// state returns the wanted connection count and the change signal under one
// lock, so a caller never waits on a channel that was already replaced.
func (w *Websocket) state() (int, chan struct{}) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.count, w.resync
}

// partition returns the sorted topics one connection should subscribe to.
func (w *Websocket) partition(index int) []string {
	w.mu.Lock()
	defer w.mu.Unlock()

	topics := make([]string, 0, len(w.topics))
	for topic := range w.topics {
		if w.shards[topic] == index {
			topics = append(topics, topic)
		}
	}

	sort.Strings(topics)

	return topics
}

// shardFor returns the connection a channel topic prefers.
func shardFor(topic string, count int) int {
	return int(fnv32a(topic) % uint32(count))
}

// fnv32a hashes a topic so its preferred connection survives a restart and a
// change to the rest of the set.
func fnv32a(value string) uint32 {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(value))

	return hash.Sum32()
}

// Run keeps the wanted number of connections subscribed and dispatches events
// until the context ends. Each connection reconnects with an exponential
// backoff, so a network drop does not stop the miner.
func (w *Websocket) Run(ctx context.Context) {
	var (
		wg   sync.WaitGroup
		live = map[int]chan struct{}{}
	)

	defer wg.Wait()

	for {
		if ctx.Err() != nil {
			w.stopAll(live)

			return
		}

		count, changed := w.state()

		// A shard whose index passed the wanted count was stopped on an
		// earlier pass and is draining; the map no longer tracks it.
		for index := 0; index < count; index++ {
			if _, ok := live[index]; ok {
				continue
			}

			stop := make(chan struct{})
			live[index] = stop

			wg.Add(1)

			go func(index int, stop chan struct{}) {
				defer wg.Done()
				w.runShard(ctx, index, stop)
			}(index, stop)
		}

		for index, stop := range live {
			if index >= count {
				close(stop)
				delete(live, index)
			}
		}

		select {
		case <-ctx.Done():
			w.stopAll(live)

			return
		case <-changed:
			// The next pass starts or stops the connections a topic change
			// needs.
		}
	}
}

// stopAll asks every live connection goroutine to end. Shards stopped on an
// earlier pass are already draining on their own.
func (w *Websocket) stopAll(live map[int]chan struct{}) {
	for _, stop := range live {
		close(stop)
	}
}

// runShard keeps one connection subscribed to its share of the topics.
func (w *Websocket) runShard(ctx context.Context, index int, stop <-chan struct{}) {
	delay := 15 * time.Second

	for {
		if ctx.Err() != nil {
			return
		}

		select {
		case <-stop:
			return
		default:
		}

		err := w.serveShard(ctx, index, stop)
		if ctx.Err() != nil {
			return
		}

		select {
		case <-stop:
			return
		default:
		}

		if err != nil {
			w.log.Warn("websocket %d closed: %s, reconnect in %s", index+1, err, delay)
		}

		select {
		case <-ctx.Done():
			return
		case <-stop:
			return
		case <-time.After(delay):
		}

		if delay < maxReconnectDelay {
			delay *= 2
		}
	}
}

// serveShard holds one connection open until it fails, the pool shrinks past
// it, or the context ends.
func (w *Websocket) serveShard(ctx context.Context, index int, stop <-chan struct{}) error {
	url := w.opts.URL
	if url == "" {
		url = PubsubURL
	}

	dialer := w.opts.Dialer
	if dialer == nil {
		clone := *websocket.DefaultDialer
		clone.Proxy = ProxyDialer(w.opts.Proxy)
		dialer = &clone
	}

	conn, response, err := dialer.DialContext(ctx, url, http.Header{})
	if response != nil {
		_ = response.Body.Close()
	}

	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}

	defer conn.Close()

	// The read below blocks until the socket dies, so a stop or a shutdown
	// closes the socket from here.
	go func() {
		select {
		case <-ctx.Done():
		case <-stop:
		}

		_ = conn.Close()
	}()

	writerDone := make(chan struct{})
	defer close(writerDone)

	go w.writeLoop(ctx, conn, index, stop, writerDone)

	w.log.Info("websocket %d connected", index+1)

	return w.readLoop(ctx, conn)
}

// writeLoop keeps the shard's subscription current and the connection alive.
// One goroutine owns the writes, because a websocket allows one writer at a
// time.
func (w *Websocket) writeLoop(ctx context.Context, conn *websocket.Conn, index int, stop <-chan struct{}, done <-chan struct{}) {
	submitted := map[string]bool{}

	if err := w.syncShardTopics(conn, index, submitted); err != nil {
		w.log.Warn("websocket subscribe failed: %s", err)

		return
	}

	// The signal is taken after the first sync, so a change that lands during
	// it still wakes the loop below.
	_, changed := w.state()

	pong := make(chan struct{}, 1)
	conn.SetPongHandler(func(string) error {
		select {
		case pong <- struct{}{}:
		default:
		}

		return nil
	})

	pinger := time.NewTicker(pingInterval)
	defer pinger.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-stop:
			return
		case <-done:
			return
		case <-changed:
			if err := w.syncShardTopics(conn, index, submitted); err != nil {
				w.log.Warn("websocket resubscribe failed: %s", err)
				_ = conn.Close()

				return
			}

			_, changed = w.state()
		case <-pinger.C:
			if err := conn.WriteControl(
				websocket.PingMessage, nil, time.Now().Add(pongTimeout),
			); err != nil {
				_ = conn.Close()

				return
			}

			select {
			case <-pong:
			case <-time.After(pongTimeout):
				// Twitch went quiet on a healthy socket. Close it so the read
				// below wakes up and the outer loop reconnects.
				w.log.Warn("no pong after ping, reconnecting")
				_ = conn.Close()

				return
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-done:
				return
			}
		}
	}
}

// syncShardTopics sends LISTEN for the shard's topics Twitch does not have yet
// and UNLISTEN for the ones it should drop. The shard's submitted set is owned
// by its write goroutine alone.
func (w *Websocket) syncShardTopics(conn *websocket.Conn, index int, submitted map[string]bool) error {
	wanted := w.partition(index)
	want := make(map[string]bool, len(wanted))
	for _, topic := range wanted {
		want[topic] = true
	}

	for _, topic := range keys(submitted) {
		if !want[topic] {
			if err := w.send(conn, "UNLISTEN", topic); err != nil {
				return err
			}

			delete(submitted, topic)
		}
	}

	for _, topic := range wanted {
		if submitted[topic] {
			continue
		}

		if err := w.send(conn, "LISTEN", topic); err != nil {
			return err
		}

		submitted[topic] = true
	}

	return nil
}

// send writes one LISTEN or UNLISTEN frame for a single topic.
func (w *Websocket) send(conn *websocket.Conn, action, topic string) error {
	return conn.WriteJSON(map[string]any{
		"type": action,
		"data": map[string]any{
			"topics":     []string{topic},
			"auth_token": w.opts.Token,
		},
		"nonce": randomNonce(30),
	})
}

// keys returns the sorted keys of a set, so the writes have a stable order.
func keys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}

	sort.Strings(out)

	return out
}

// readLoop dispatches messages until the socket fails.
func (w *Websocket) readLoop(ctx context.Context, conn *websocket.Conn) error {
	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			return err
		}

		if err := w.handle(payload); err != nil {
			// A payload we cannot read is not worth a reconnect.
			w.log.Warn("websocket message ignored: %s", err)
		}
	}
}

// handle decodes one frame and dispatches it.
func (w *Websocket) handle(payload []byte) error {
	var frame pubsubFrame
	if err := json.Unmarshal(payload, &frame); err != nil {
		return fmt.Errorf("decode frame: %w", err)
	}

	switch frame.Type {
	case "MESSAGE":
		return w.dispatch(frame.Data.Topic, []byte(frame.Data.Message))
	case "RESPONSE":
		return nil
	case "RECONNECT":
		return errors.New("Twitch asked for a reconnect")
	default:
		// PONG, and anything else Twitch adds later.
		return nil
	}
}

// dispatch routes one topic message to the engine.
func (w *Websocket) dispatch(topic string, payload []byte) error {
	switch {
	case strings.HasPrefix(topic, topicDrops+"."):
		return w.dropEvent(payload)
	case strings.HasPrefix(topic, topicNotifications+"."):
		return w.notificationEvent(payload)
	case strings.HasPrefix(topic, topicChannelStream+"."):
		return w.streamStateEvent(topicID(topic), payload)
	case strings.HasPrefix(topic, topicChannelSettings+"."):
		return w.streamSettingsEvent(topicID(topic), payload)
	default:
		return fmt.Errorf("unknown topic %q", topic)
	}
}

// topicID returns the ID a topic ends with, so
// "video-playback-by-id.123" gives "123".
func topicID(topic string) string {
	if index := strings.LastIndex(topic, "."); index >= 0 {
		return topic[index+1:]
	}

	return ""
}

// streamStateEvent applies a channel going up, going down, or a viewer change.
func (w *Websocket) streamStateEvent(channelID string, payload []byte) error {
	var event streamStateEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode stream state: %w", err)
	}

	if w.opts.On == nil {
		return nil
	}

	channel := Channel{ID: channelID}

	switch event.Type {
	case "stream-down":
		channel.Online = false
	case "viewcount":
		channel.Online = true
		channel.Viewers = event.Viewers
	case "stream-up":
		// The event says the stream went up. The game is unknown until the next
		// settings event or a refresh, so the last known game stays.
		channel.Online = true
	default:
		return nil
	}

	w.opts.On.ChannelState(channel)

	return nil
}

// streamSettingsEvent applies a channel switching to another game.
func (w *Websocket) streamSettingsEvent(channelID string, payload []byte) error {
	var event streamSettingsEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode stream settings: %w", err)
	}

	if w.opts.On == nil || event.Type != "broadcast_settings_update" {
		return nil
	}

	if channelID == "" {
		channelID = string(event.ChannelID)
	}

	w.opts.On.ChannelGame(Channel{
		ID:   channelID,
		Game: Game{ID: string(event.GameID), Name: event.Game},
	})

	return nil
}

// dropEvent applies progress minutes and claims a finished drop.
func (w *Websocket) dropEvent(payload []byte) error {
	var event dropEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode drop event: %w", err)
	}

	switch event.Type {
	case "drop-progress":
		if w.opts.On != nil {
			w.opts.On.ProgressReported(
				event.Data.DropID, event.Data.CurrentProgress, event.Data.RequiredProgress,
			)
		}
	case "drop-claim":
		if w.opts.On != nil {
			w.opts.On.ClaimIDReported(event.Data.DropID, event.Data.DropInstanceID)
		}
	}

	return nil
}

// notificationEvent reports a new notification to the engine.
func (w *Websocket) notificationEvent(payload []byte) error {
	var event notificationEvent
	if err := json.Unmarshal(payload, &event); err != nil {
		return fmt.Errorf("decode notification: %w", err)
	}

	if event.Type != "create-notification" || w.opts.On == nil {
		return nil
	}

	w.opts.On.NotificationReceived(event.Data.Notification.ID, event.Data.Notification.Type)

	return nil
}

// pubsubFrame is one websocket frame. Data.Message holds JSON inside JSON.
type pubsubFrame struct {
	Type string `json:"type"`
	Data struct {
		Topic   string `json:"topic"`
		Message string `json:"message"`
	} `json:"data"`
}

// dropEvent is the payload of a user-drop-events message.
type dropEvent struct {
	Type string `json:"type"`
	Data struct {
		DropID           string `json:"drop_id"`
		DropInstanceID   string `json:"drop_instance_id"`
		CurrentProgress  int    `json:"current_progress_min"`
		RequiredProgress int    `json:"required_progress_min"`
	} `json:"data"`
}

// streamStateEvent is the payload of a video-playback-by-id message.
type streamStateEvent struct {
	Type    string `json:"type"`
	Viewers int    `json:"viewers"`
}

// streamSettingsEvent is the payload of a broadcast-settings-update message.
// Twitch sends the game ID as a number here and as a string elsewhere, so
// flexID reads both.
type streamSettingsEvent struct {
	Type      string `json:"type"`
	ChannelID flexID `json:"channel_id"`
	GameID    flexID `json:"game_id"`
	Game      string `json:"game"`
}

// flexID is an ID Twitch may send as a number or as a quoted string.
type flexID string

func (f *flexID) UnmarshalJSON(raw []byte) error {
	*f = flexID(strings.Trim(string(raw), `"`))

	return nil
}

// notificationEvent is the payload of an onsite-notifications message.
type notificationEvent struct {
	Type string `json:"type"`
	Data struct {
		Notification struct {
			ID   string `json:"id"`
			Type string `json:"type"`
		} `json:"notification"`
	} `json:"data"`
}
