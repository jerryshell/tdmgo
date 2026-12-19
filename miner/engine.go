package miner

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"app/internal/logsafe"
)

// Interface languages.
const (
	LanguageEnglish = "en"
	LanguageChinese = "zh-CN"
)

// DefaultLanguage is the language used before one is picked.
const DefaultLanguage = LanguageEnglish

// KnownLanguage reports whether an interface language exists. One list decides,
// so a new language is added in one place.
func KnownLanguage(code string) bool {
	switch code {
	case LanguageEnglish, LanguageChinese:
		return true
	default:
		return false
	}
}

// Priority modes decide which campaign the miner works on first. They match the
// upstream Python miner. The scope is not one of them: mining only the priority
// list is Settings.PriorityOnly, so a person keeps the strategy they picked while
// the scope is on.
const (
	// PriorityEndingSoonest works on the campaign that ends first.
	PriorityEndingSoonest = "ending_soonest"
	// PriorityLowAvailability works on the campaign with the least slack: the
	// fewest minutes of grace between what its drops still need and the windows
	// that close on them.
	PriorityLowAvailability = "low_availability"
)

// LegacyPriorityOnly is the value older versions stored as a priority mode to
// mean "only the priority list". It named a scope and a strategy at once, so it
// is read as both and never written again.
const LegacyPriorityOnly = "priority_only"

// campaignSlackMargin is how many minutes of grace another campaign must have
// less than the one being mined before a refresh replaces it. Two campaigns that
// both have room are worth the same to the miner, so a hair-trigger switch only
// costs a channel change and the minutes watched on the way.
const campaignSlackMargin = 10 * time.Minute

// Hold reasons explain why the campaign being mined is not the first of the
// ranking. An empty reason means there is nothing to explain.
const (
	// HoldManual is a campaign a person picked, which outranks the ranking.
	HoldManual = "manual"
	// HoldNoChannel is a ranking's first campaign no tracked live channel can
	// play right now.
	HoldNoChannel = "no_channel"
	// HoldSlack is a campaign the ranking's first did not beat by
	// campaignSlackMargin under PriorityLowAvailability.
	HoldSlack = "slack_margin"
	// HoldDeadline is a campaign the ranking's first does not end before under
	// PriorityEndingSoonest.
	HoldDeadline = "deadline"
)

// States reported by the engine.
const (
	StateLoggedOut = "logged_out"
	StateIdle      = "idle"
	StateFetching  = "fetching"
	StateWatching  = "watching"
	StateStopped   = "stopped"
	StateError     = "error"
)

// Errors a manual channel switch can report.
var (
	// ErrChannelUnknown reports a channel the engine does not track.
	ErrChannelUnknown = errors.New("channel is not tracked")
	// ErrChannelOffline reports a tracked channel that is not live.
	ErrChannelOffline = errors.New("channel is offline")
	// ErrChannelNoCampaign reports a live channel that cannot progress any
	// campaign the settings allow.
	ErrChannelNoCampaign = errors.New("no campaign can be earned on this channel")
)

// Settings are the user-chosen mining options.
type Settings struct {
	PriorityMode        string   `json:"priority_mode"`
	Language            string   `json:"language"`
	Proxy               string   `json:"proxy"`
	Priority            []string `json:"priority"`
	Exclude             []string `json:"exclude"`
	EnableBadgesEmotes  bool     `json:"enable_badges_emotes"`
	AvailableDropsCheck bool     `json:"available_drops_check"`
	ConnectionQuality   int      `json:"connection_quality"`
	RefreshInterval     int      `json:"refresh_interval"`
	// PriorityOnly mines only the games in the priority list. It is a scope and
	// not a ranking: PriorityMode still orders the campaigns the list leaves
	// tied, which is every campaign of one game.
	PriorityOnly bool `json:"priority_only"`
	// Stopped is stored beside the settings, so an account that was stopped
	// stays stopped across a restart.
	Stopped bool `json:"stopped"`
}

// DefaultSettings returns the settings a new install starts with.
func DefaultSettings() Settings {
	return Settings{
		PriorityMode:       PriorityLowAvailability,
		Language:           DefaultLanguage,
		Proxy:              "",
		Priority:           []string{},
		Exclude:            []string{},
		EnableBadgesEmotes: false,
		ConnectionQuality:  1,
		RefreshInterval:    60,
		PriorityOnly:       false,
	}
}

// Normalize fills in missing or invalid values.
func (s Settings) Normalize() Settings {
	out := s

	// A value an older version stored named a scope and a strategy at once:
	// read it as the scope it named, with the strategy the interface showed
	// beside it.
	if out.PriorityMode == LegacyPriorityOnly {
		out.PriorityOnly = true
		out.PriorityMode = PriorityLowAvailability
	}

	switch out.PriorityMode {
	case PriorityEndingSoonest, PriorityLowAvailability:
	default:
		out.PriorityMode = PriorityLowAvailability
	}

	if out.RefreshInterval < 15 {
		out.RefreshInterval = 60
	}

	if out.ConnectionQuality < 1 {
		out.ConnectionQuality = 1
	}

	if out.ConnectionQuality > 6 {
		out.ConnectionQuality = 6
	}

	if !KnownLanguage(out.Language) {
		out.Language = LanguageEnglish
	}

	if out.Proxy != "" {
		if parsed, err := url.Parse(out.Proxy); err != nil || parsed.Host == "" {
			out.Proxy = ""
		}
	}

	if out.Priority == nil {
		out.Priority = []string{}
	}

	if out.Exclude == nil {
		out.Exclude = []string{}
	}

	return out
}

// queuePreview is how many campaigns of the ranking a snapshot carries. The
// status call runs every five seconds, so the queue is a preview and the rest
// stays in the inventory; the number is here and not in a page.
const queuePreview = 10

// QueueEntry is one campaign of the ranking, in the order the miner works
// through them. It carries what a row draws and no drop or channel, because it
// travels with every status poll.
type QueueEntry struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Game             string    `json:"game"`
	GameSlug         string    `json:"game_slug"`
	EndsAt           time.Time `json:"ends_at"`
	RemainingMinutes int       `json:"remaining_minutes"`
	// SlackMinutes is the campaign's tightest slack as of the last refresh:
	// the minutes before a drop's window closes less the minutes it and the
	// drops it waits behind still need. The smallest ranks first under the
	// tightest-schedule mode, and a negative number is time already short.
	// It is null when nothing is left to earn.
	SlackMinutes *int `json:"slack_minutes"`
	// PriorityRank is the game's place in the priority list, counting from 1,
	// or 0 when the list does not name the game. It is the first key of the
	// ranking.
	PriorityRank int `json:"priority_rank"`
	// Mining marks the campaign worked on now. It is not always the first row:
	// a refresh holds the current campaign until another can take over.
	Mining bool `json:"mining"`
	// Manual marks the campaign a person picked, which outranks the ranking
	// while it can still be earned.
	Manual bool `json:"manual"`
}

// Snapshot is a copy of the engine state for the web UI.
type Snapshot struct {
	State      string       `json:"state"`
	Detail     string       `json:"detail"`
	Login      string       `json:"login"`
	UserID     string       `json:"user_id"`
	Channel    *Channel     `json:"channel"`
	Campaign   *Campaign    `json:"campaign"`
	Drop       *Drop        `json:"drop"`
	Queue      []QueueEntry `json:"queue"`
	QueueTotal int          `json:"queue_total"`
	// HoldReason names why Campaign is not the first of Queue, and is empty
	// when it is.
	HoldReason    string     `json:"hold_reason"`
	Campaigns     []Campaign `json:"campaigns"`
	Games         []Game     `json:"games"`
	ClaimedTotal  int        `json:"claimed_total"`
	ClaimedToday  int        `json:"claimed_today"`
	LastHeartbeat time.Time  `json:"last_heartbeat"`
	LastRefresh   time.Time  `json:"last_refresh"`
	LastError     string     `json:"last_error"`
	Stopped       bool       `json:"stopped"`
	Settings      Settings   `json:"settings"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

// ClaimEvent describes a drop the engine claimed.
type ClaimEvent struct {
	DropID     string    `json:"drop_id"`
	DropName   string    `json:"drop_name"`
	CampaignID string    `json:"campaign_id"`
	Game       string    `json:"game"`
	Rewards    string    `json:"rewards"`
	ClaimedAt  time.Time `json:"claimed_at"`
}

// Engine runs the miner state machine. It is safe for concurrent use.
type Engine struct {
	client *Client

	mu        sync.RWMutex
	settings  Settings
	state     string
	detail    string
	identity  Identity
	campaigns []Campaign
	ranked    []Campaign
	channel   *Channel
	campaign  *Campaign
	drop      *Drop
	// manualCampaign is the campaign a person picked on the dashboard. It
	// outranks the ranking until the campaign can no longer be earned, the
	// settings change, or the account reloads.
	manualCampaign string
	// holdReason is why the campaign being mined is not the first of the
	// ranking, as the last pick left it.
	holdReason string
	// rewardImages maps a claimed reward's name to its own image, from the last
	// refresh. Nothing stores it.
	rewardImages  map[string]string
	claimedTotal  int
	claimedToday  int
	claimedDay    string
	lastHeartbeat time.Time
	lastRefresh   time.Time
	lastError     string
	stopped       bool

	onClaim func(ClaimEvent)
	// claimedIDs holds the drop IDs already claimed, so a re-login or a
	// refresh cannot count the same drop twice.
	claimedIDs map[string]bool
	// previousClaimed holds the claim state seen at the last refresh.
	previousClaimed map[string]bool
	// progressMisses counts the beats the watched channel reported no drop
	// for. The mining loop writes it, and a manual switch from a handler clears
	// it, so e.mu guards it.
	progressMisses int
	// silentUntil holds the channel IDs left for not reporting a drop, and the
	// moment each one becomes a candidate again.
	silentUntil   map[string]time.Time
	channels      map[string]Channel
	pendingOnline map[string]*time.Timer
	// onlineDelay is how long a stream-up event waits before the channel is
	// checked for real.
	onlineDelay time.Duration
	// claimBeatDelay is how long the engine waits after a claim before it sends
	// the watch payload again.
	claimBeatDelay time.Duration
	// stagger is how long the first refresh waits after Run starts.
	stagger         time.Duration
	switchRequested bool
	// live is the websocket the engine owns, nil while signed out.
	live     *Websocket
	liveCtx  context.Context
	liveStop context.CancelFunc
	failures int

	log *LogBuffer

	wake chan struct{}

	// stranded counts the scans in a row that left each campaign with no
	// channel, so a warning is news and not the state of every refresh.
	stranded map[string]int
	// unfinishable names the campaigns a warning already covered, so a refresh
	// every minute writes one line and not sixty.
	unfinishable map[string]bool
}

// EngineOptions configures an Engine.
type EngineOptions struct {
	// Client is a validated Twitch client. It may be nil, as when the app
	// starts without a valid token.
	Client *Client
	// Settings are normalized before they reach the engine.
	Settings Settings
	// Log receives engine messages. A new buffer is created when nil.
	Log *LogBuffer
	// OnClaim is called after a drop is claimed. It may be nil.
	OnClaim func(ClaimEvent)
	// OnlineDelay overrides how long a stream-up event waits before the
	// channel is checked for real. Zero uses the production delay.
	OnlineDelay time.Duration
	// Stagger delays the first refresh after Run starts, so the accounts of one
	// install do not ask Twitch for an inventory in the same second. Zero
	// refreshes at once, which is what a lone account has always done.
	Stagger time.Duration
}

// defaultOnlineDelay is how long a stream-up event waits before the channel is
// checked for real.
const defaultOnlineDelay = 2 * time.Minute

// defaultClaimBeatDelay is how long the engine waits after a claim before it
// sends the watch payload again. Twitch needs about 4 to 20 seconds to move to
// the next drop on the channel, and only a payload starts it, so a claim that
// waited for the mining loop's next beat would count nothing for a part of that
// drop.
const defaultClaimBeatDelay = 4 * time.Second

// NewEngine returns an engine in the idle state.
func NewEngine(opts EngineOptions) *Engine {
	logBuffer := opts.Log
	if logBuffer == nil {
		logBuffer = NewLogBuffer(500)
	}

	onlineDelay := opts.OnlineDelay
	if onlineDelay <= 0 {
		onlineDelay = defaultOnlineDelay
	}

	engine := &Engine{
		client:          opts.Client,
		settings:        opts.Settings.Normalize(),
		state:           StateLoggedOut,
		detail:          "waiting for login",
		log:             logBuffer,
		wake:            make(chan struct{}, 1),
		onClaim:         opts.OnClaim,
		claimedIDs:      map[string]bool{},
		previousClaimed: map[string]bool{},
		silentUntil:     map[string]time.Time{},
		pendingOnline:   map[string]*time.Timer{},
		stranded:        map[string]int{},
		unfinishable:    map[string]bool{},
		onlineDelay:     onlineDelay,
		claimBeatDelay:  defaultClaimBeatDelay,
		stagger:         opts.Stagger,
	}

	if opts.Client != nil {
		engine.identity = opts.Client.Identity()
		if engine.identity.UserID != "" {
			engine.state = StateIdle
			engine.detail = "ready"
		}
	}

	return engine
}

// Log returns the engine's log buffer.
func (e *Engine) Log() *LogBuffer { return e.log }

// Client returns the Twitch client, which is nil before login.
func (e *Engine) Client() *Client {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return e.client
}

// SetClient installs a validated client and clears the previous inventory.
func (e *Engine) SetClient(client *Client) {
	e.mu.Lock()
	e.client = client
	e.identity = client.Identity()
	stopped := e.stopped
	if stopped {
		e.state = StateStopped
		e.detail = "stopped"
	} else {
		e.state = StateIdle
		e.detail = "ready"
	}
	e.lastError = ""
	e.campaigns = nil
	e.ranked = nil
	e.rewardImages = nil
	e.campaign = nil
	e.drop = nil
	e.manualCampaign = ""
	e.holdReason = ""
	e.channel = nil
	e.channels = map[string]Channel{}
	e.silentUntil = map[string]time.Time{}
	e.clearPendingOnlineLocked()
	// A new client may be a new account, so the next step must refresh at once
	// instead of waiting for the interval.
	e.lastRefresh = time.Time{}
	e.mu.Unlock()

	e.log.Info("login successful, user ID: %s", client.Identity().UserID)

	// The subscription carries the account's token and user ID, so a new login
	// replaces the old connection. A stopped account opens no live connection
	// until Start runs the loop again.
	if !stopped {
		e.startLive(e.runContext())
		e.setTopics()
	}

	e.Kick()
}

// runContext returns the context Run was given, or a plain one before it runs.
func (e *Engine) runContext() context.Context {
	e.mu.RLock()
	ctx := e.liveCtx
	e.mu.RUnlock()

	if ctx == nil {
		return context.Background()
	}

	return ctx
}

// SetLoggedOut records that no valid client is available.
func (e *Engine) SetLoggedOut(reason string) {
	e.mu.Lock()
	e.client = nil
	e.identity = Identity{}
	if e.stopped {
		e.state = StateStopped
		e.detail = "stopped"
	} else {
		e.state = StateLoggedOut
		e.detail = reason
	}
	e.channel = nil
	e.campaign = nil
	e.drop = nil
	e.rewardImages = nil
	e.manualCampaign = ""
	e.holdReason = ""
	e.channels = map[string]Channel{}
	e.clearPendingOnlineLocked()
	e.mu.Unlock()

	e.stopLive()
	e.log.Warn("not logged in: %s", reason)
}

// Settings returns the current settings.
func (e *Engine) Settings() Settings {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return cloneSettings(e.settings)
}

// UpdateSettings replaces the settings and wakes the engine so the change
// takes effect at once.
func (e *Engine) UpdateSettings(settings Settings) {
	normalized := settings.Normalize()

	e.mu.Lock()
	// The caller keeps its own slices, so the engine takes a copy rather than a
	// handle on values it does not own.
	e.settings = cloneSettings(normalized)
	// A settings change is an explicit request to re-rank, so a manual pick
	// stops holding the old campaign.
	e.manualCampaign = ""
	e.holdReason = ""
	// The ranking depends on the settings, so refresh on the next step instead
	// of waiting for the interval.
	e.lastRefresh = time.Time{}
	e.mu.Unlock()

	e.log.Info("settings updated: mode=%s priority=%s exclude=%s", normalized.PriorityMode,
		logsafe.Line(strings.Join(normalized.Priority, ",")), logsafe.Line(strings.Join(normalized.Exclude, ",")))
	e.Kick()
}

// Stop ends mining and keeps the last inventory on screen. The account stays
// stopped across a restart, because the service stores the choice; Start is
// the way back.
func (e *Engine) Stop() {
	e.mu.Lock()
	e.stopped = true
	e.state = StateStopped
	e.detail = "stopped"
	e.mu.Unlock()

	e.stopLive()
	e.log.Info("mining stopped")
	e.Kick()
}

// Start continues mining after a Stop. Without a token there is nothing to
// mine, so the state stays logged out until a sign-in arrives.
func (e *Engine) Start() {
	e.mu.Lock()
	e.stopped = false

	if e.client == nil {
		e.state = StateLoggedOut
		e.detail = "waiting for a sign-in"
	} else {
		e.state = StateIdle
		e.detail = "starting"
	}
	e.mu.Unlock()

	e.log.Info("mining started")
	e.Kick()
}

// Stopped reports whether mining is stopped for this account.
func (e *Engine) Stopped() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return e.stopped
}

// Kick wakes the engine loop so it re-evaluates its work.
func (e *Engine) Kick() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

// Snapshot returns a copy of the current state, the inventory included.
func (e *Engine) Snapshot() Snapshot {
	return e.snapshot(true)
}

// StatusSnapshot returns the state the status call reads: the same fields, with
// no inventory.
//
// The dashboard asks for the status every five seconds, and copying every
// campaign and drop for a field it never reads grew with the inventory while
// the answer stayed the same. The inventory has its own call, and its own
// moment.
func (e *Engine) StatusSnapshot() Snapshot {
	return e.snapshot(false)
}

// snapshot builds the state. withInventory copies the campaigns and collects
// the games, which are the two parts that grow with the inventory.
func (e *Engine) snapshot(withInventory bool) Snapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()

	snapshot := Snapshot{
		State:         e.state,
		Detail:        e.detail,
		Login:         e.identity.Login,
		UserID:        e.identity.UserID,
		ClaimedTotal:  e.claimedTotal,
		ClaimedToday:  e.claimedToday,
		LastHeartbeat: e.lastHeartbeat,
		LastRefresh:   e.lastRefresh,
		LastError:     e.lastError,
		Stopped:       e.stopped,
		Settings:      cloneSettings(e.settings),
		HoldReason:    e.holdReason,
		UpdatedAt:     time.Now(),
	}

	if e.channel != nil {
		channel := *e.channel
		snapshot.Channel = &channel
	}

	if e.campaign != nil {
		campaign := *e.campaign
		campaign.Drops = append([]Drop(nil), e.campaign.Drops...)
		snapshot.Campaign = &campaign
	}

	if e.drop != nil {
		drop := *e.drop
		snapshot.Drop = &drop
	}

	snapshot.Queue, snapshot.QueueTotal = e.queueLocked()

	if withInventory {
		snapshot.Campaigns = cloneCampaigns(e.campaigns)
		snapshot.Games = collectGames(e.campaigns)
	}

	return snapshot
}

// GameSlugs maps each known game's lowercased name to its Twitch slug. A
// stored claim names only the game, so the page reads the slug here instead of
// keeping a second copy of the inventory.
func (e *Engine) GameSlugs() map[string]string {
	e.mu.RLock()
	defer e.mu.RUnlock()

	slugs := make(map[string]string, len(e.campaigns))

	for _, campaign := range e.campaigns {
		name := strings.ToLower(strings.TrimSpace(campaign.Game.Name))
		if name != "" && campaign.Game.Slug != "" {
			slugs[name] = campaign.Game.Slug
		}
	}

	return slugs
}

// queueLocked builds the queue preview from the ranking the last refresh left
// behind. The order is the ranking's and is not worked out again, so the page
// and the campaign pick cannot disagree. e.mu is held.
func (e *Engine) queueLocked() ([]QueueEntry, int) {
	total := len(e.ranked)
	if total == 0 {
		return []QueueEntry{}, 0
	}

	count := min(total, queuePreview)
	entries := make([]QueueEntry, 0, count)

	// The slack reads the same moment the ranking did: the last refresh. A
	// fresh clock would shrink every row between refreshes while the order
	// stays where the refresh put it.
	now := e.lastRefresh

	for _, campaign := range e.ranked[:count] {
		entry := QueueEntry{
			ID:               campaign.ID,
			Name:             campaign.Name,
			Game:             campaign.Game.Name,
			GameSlug:         campaign.Game.Slug,
			EndsAt:           campaign.EndsAt,
			RemainingMinutes: campaign.RemainingMinutes(),
			Mining:           e.campaign != nil && e.campaign.ID == campaign.ID,
			Manual:           e.manualCampaign != "" && e.manualCampaign == campaign.ID,
		}

		if slack, ok := campaign.tightestSlack(now); ok {
			minutes := int(slack / time.Minute)
			entry.SlackMinutes = &minutes
		}

		// priorityRank answers the index when the list names the game and one
		// past the end when it does not, so only an index is a place.
		if rank := priorityRank(e.settings.Priority, campaign.Game.Name); rank < len(e.settings.Priority) {
			entry.PriorityRank = rank + 1
		}

		entries = append(entries, entry)
	}

	return entries, total
}

// cloneSettings copies the slices a caller could write into, so a snapshot is a
// value and not a window on the engine.
func cloneSettings(settings Settings) Settings {
	settings.Priority = append([]string(nil), settings.Priority...)
	settings.Exclude = append([]string(nil), settings.Exclude...)

	return settings
}

// cloneCampaigns copies campaigns and their drop slices, so a snapshot stays
// valid while the engine writes progress into its own copies.
func cloneCampaigns(campaigns []Campaign) []Campaign {
	if campaigns == nil {
		return nil
	}

	out := make([]Campaign, len(campaigns))
	for index, campaign := range campaigns {
		out[index] = campaign
		out[index].Drops = append([]Drop(nil), campaign.Drops...)
	}

	return out
}

func collectGames(campaigns []Campaign) []Game {
	seen := map[string]bool{}
	games := []Game{}

	for _, campaign := range campaigns {
		if campaign.Game.Name == "" || seen[campaign.Game.Name] {
			continue
		}

		seen[campaign.Game.Name] = true
		games = append(games, campaign.Game)
	}

	sort.Slice(games, func(i, j int) bool { return games[i].Name < games[j].Name })

	return games
}

// Run mines until ctx ends.
func (e *Engine) Run(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}

	e.startLive(ctx)
	defer e.stopLive()

	go e.keepBeating(ctx, heartbeatGap)

	if !e.holdStagger(ctx) {
		return
	}

	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		default:
		}

		err := e.step(ctx)
		if err == nil {
			e.failures = 0
		} else {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return
			}

			e.fail(ctx, err)
		}

		if !e.sleep(ctx, 3*time.Second) {
			return
		}
	}
}

// startLive opens the account's websocket, replacing any previous connection.
func (e *Engine) startLive(ctx context.Context) {
	e.stopLive()

	client := e.Client()
	if client == nil {
		return
	}

	identity := client.Identity()
	if identity.UserID == "" {
		return
	}

	liveCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	socket := NewWebsocket(WebsocketOptions{
		Token:  client.Token(),
		UserID: identity.UserID,
		On:     e,
		Log:    e.log,
		Proxy:  e.Settings().Proxy,
	})

	e.mu.Lock()
	e.live = socket
	e.liveCtx = liveCtx
	e.liveStop = cancel
	e.mu.Unlock()

	go socket.Run(liveCtx)
}

// stopLive closes the account's websocket, if one is open.
func (e *Engine) stopLive() {
	e.mu.Lock()
	socket, cancel := e.live, e.liveStop
	e.live, e.liveStop, e.liveCtx = nil, nil, nil
	e.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	_ = socket
}

// setTopics pushes the tracked channel list to the websocket.
func (e *Engine) setTopics() {
	e.mu.RLock()
	socket := e.live
	e.mu.RUnlock()

	if socket != nil {
		socket.SetTopics(e.channelIDs())
	}
}

// sleep waits for delay, or until Kick is called. It reports false when the
// context ended.
func (e *Engine) sleep(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	case <-e.wake:
		return true
	}
}

func (e *Engine) step(ctx context.Context) error {
	if e.Stopped() {
		e.setState(StateStopped, "stopped")
		e.sleep(ctx, 15*time.Second)

		return nil
	}

	client := e.Client()
	if client == nil {
		e.setState(StateLoggedOut, "waiting for a sign-in")
		e.sleep(ctx, 30*time.Second)

		return nil
	}

	if e.needsRefresh() {
		return e.refresh(ctx, client)
	}

	campaign, _ := e.activeCampaign()
	if campaign == nil {
		e.setState(StateIdle, "no campaign available")
		e.clearWatching()
		e.sleep(ctx, 30*time.Second)

		return nil
	}

	switchRequested := e.takeSwitchRequest()

	channel := e.watchingChannel()
	if !switchRequested && channel != nil && e.channelEarns(*channel, *campaign) {
		return e.mine(ctx, client)
	}

	// A tracked channel that a live event says is online comes first, so a
	// channel switch costs no GraphQL call.
	next, nextCampaign, drop := e.bestTrackedChannel()
	if next == nil {
		var err error

		next, nextCampaign, drop, err = e.pickAnyChannel(ctx, client)
		if err != nil {
			return err
		}
	}

	if next == nil {
		e.setState(StateIdle, "no live channel found")
		e.clearWatching()
		e.sleep(ctx, 60*time.Second)

		return nil
	}

	e.switchChannel(*next, *nextCampaign, drop)

	return e.mine(ctx, client)
}

func (e *Engine) setState(state, detail string) {
	e.mu.Lock()
	changed := e.state != state || e.detail != detail
	e.state = state
	e.detail = detail
	e.mu.Unlock()

	// Log each change, so the state trail survives a bug report.
	if changed {
		e.log.Info("state: %s (%s)", state, detail)
	}
}

func (e *Engine) fail(ctx context.Context, err error) {
	e.log.Error("%s", err.Error())

	if errors.Is(err, ErrUnauthorized) {
		e.SetLoggedOut("Twitch rejected the token; sign in again")

		return
	}

	e.mu.Lock()
	e.state = StateError
	e.detail = err.Error()
	e.lastError = err.Error()
	e.mu.Unlock()

	// Back off so a failing endpoint is not hammered during an outage.
	e.failures++
	e.sleep(ctx, failureBackoff(e.failures))
}

func failureBackoff(failures int) time.Duration {
	const (
		base = 15 * time.Second
		max  = 5 * time.Minute
	)

	if failures < 1 {
		return base
	}

	delay := base
	for range failures - 1 {
		delay *= 2
		if delay >= max {
			return max
		}
	}

	return delay
}

func (e *Engine) needsRefresh() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if e.lastRefresh.IsZero() {
		return true
	}

	return time.Since(e.lastRefresh) >= RefreshInterval(e.settings)
}

// RefreshInterval is how long the engine waits between inventories. It is the
// one place the settings' seconds become a duration, so the wait before the
// first refresh and the wait between refreshes cannot disagree.
func RefreshInterval(settings Settings) time.Duration {
	return time.Duration(settings.RefreshInterval) * time.Second
}

// staggerStep is the offset one account adds to the next. Seven seconds is
// coprime with the minute and with every interval the settings allow, so the
// accounts of one install land on different seconds rather than on one.
const staggerStep = 7 * time.Second

// RefreshStagger returns how long the account's first refresh waits after the
// engine starts: its place inside the interval, so N accounts started together
// do not ask Twitch in the same second. It staggers the first fetch alone; the
// interval itself stays the same for every account.
func RefreshStagger(accountID int64, interval time.Duration) time.Duration {
	if interval <= 0 || accountID <= 0 {
		return 0
	}

	return (time.Duration(accountID) * staggerStep) % interval
}

// holdStagger waits out the engine's offset before the first inventory. The
// offset is written into lastRefresh instead of being counted here, so
// needsRefresh stays the only thing that decides when a refresh happens: the
// refresh is due when the wait ends, and not one step earlier. It reports false
// when the context ended.
func (e *Engine) holdStagger(ctx context.Context) bool {
	e.mu.Lock()
	due := time.Now().Add(e.stagger)
	e.lastRefresh = due.Add(-RefreshInterval(e.settings))
	e.mu.Unlock()

	for {
		wait := time.Until(due)
		if wait <= 0 {
			return true
		}

		// A wake ends the wait early, so the remaining offset is waited again.
		if !e.sleep(ctx, wait) {
			return false
		}
	}
}

func (e *Engine) watchingChannel() *Channel {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if e.channel == nil {
		return nil
	}

	channel := *e.channel

	return &channel
}

func (e *Engine) activeCampaign() (*Campaign, *Drop) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if e.campaign == nil {
		return nil, nil
	}

	campaign := *e.campaign
	campaign.Drops = append([]Drop(nil), e.campaign.Drops...)

	var drop *Drop
	if e.drop != nil {
		copied := *e.drop
		drop = &copied
	}

	return &campaign, drop
}

func (e *Engine) clearWatching() {
	e.mu.Lock()
	e.channel = nil
	e.drop = nil
	e.mu.Unlock()
}

// channelEarns reports whether the campaign can be progressed on the channel.
func (e *Engine) channelEarns(channel Channel, campaign Campaign) bool {
	if !campaign.CanEarn(time.Now()) {
		return false
	}

	if len(campaign.AllowChannels) == 0 {
		if campaign.Game.IsSpecial() {
			return true
		}

		// A channel whose game is not known cannot earn a plain campaign, so a
		// game change on the channel parks the miner until it switches.
		if channel.Game.ID != "" && campaign.Game.ID != "" {
			return channel.Game.ID == campaign.Game.ID
		}

		return channel.Game.Slug != "" && channel.Game.Slug == campaign.Game.Slug
	}

	for _, allowed := range campaign.AllowChannels {
		if allowed.ID == channel.ID {
			return true
		}
	}

	return false
}

// campaignScan is one campaign with the live channels a scan found for it,
// before the available drops check has run. A campaign whose own request failed
// carries its error, so one game's failure costs its own channels alone.
type campaignScan struct {
	campaign Campaign
	channels []Channel
	err      error
}

// gatherChannels rebuilds the tracked channel set from the campaigns a refresh
// wants to scan, so a channel that no longer qualifies drops out of the
// websocket subscription.
//
// The scan runs in three phases, because one request per channel was most of a
// refresh: every campaign's candidates are collected first, one batch then asks
// Twitch which campaigns each candidate pays out, and only then is the set
// filtered and capped.
//
// Only the requests travel at once, scanWorkers of them at a time. Every answer
// is assembled here, on one goroutine, so the same inventory builds the same set
// however the answers are ordered on their way back.
func (e *Engine) gatherChannels(ctx context.Context, client *Client, campaignsToScan []Campaign) {
	// A scan is the expensive part of a refresh, so what it learns once it keeps
	// for the rest of the scan.
	scan := newScanCache()

	// Phase A: the candidates of each campaign, in the order the refresh ranked
	// them. A campaign that fails here costs its own channels and nothing else.
	candidates := make([]campaignScan, 0, len(campaignsToScan))
	all := []Channel{}
	candidateIDs := map[string]bool{}

	// Phase A walks the ranking a few campaigns at a time, because the budget
	// below can only be read from answers that have arrived.
	for start := 0; start < len(campaignsToScan); start += scanWorkers {
		// The scan stops collecting well before a huge inventory could spend it
		// all on channels the topic pool drops. The budget is a multiple of the
		// pool, not the pool itself: the available drops check runs after this
		// loop, so a candidate that is collected and then filtered out still
		// leaves room for the paying channel behind it.
		if len(candidateIDs) >= maxScanCandidates {
			break
		}

		end := min(start+scanWorkers, len(campaignsToScan))

		for _, entry := range e.scanCandidates(ctx, client, campaignsToScan[start:end], scan) {
			if entry.err != nil {
				e.log.Warn("channel scan for %s failed: %s", entry.campaign.Game.Name, entry.err.Error())

				continue
			}

			for _, channel := range entry.channels {
				candidateIDs[channel.ID] = true
			}

			all = append(all, entry.channels...)
			candidates = append(candidates, entry)
		}
	}

	// Phase B: one batch answers the available drops check for the candidates it
	// decides, because what a channel pays out is a fact about the channel. A
	// campaign with no allow list was scanned through a drops filtered directory
	// and needs no answer, so a scan of such campaigns spends no request here.
	checked := make([]Channel, 0, len(all))

	for _, entry := range candidates {
		if len(entry.campaign.AllowChannels) > 0 {
			checked = append(checked, entry.channels...)
		}
	}

	e.loadAvailable(ctx, client, checked, scan)

	// Phase C: filter each campaign's candidates by its own answer, then fill the
	// set in rank order.
	fresh := map[string]Channel{}

	for _, entry := range candidates {
		for _, channel := range e.filterPaying(entry.campaign, entry.channels, scan, campaignsToScan) {
			if len(fresh) >= maxTrackedChannels {
				break
			}

			if _, exists := fresh[channel.ID]; exists {
				continue
			}

			fresh[channel.ID] = channel
		}
	}

	// The channel being watched stays tracked even when the scan missed it, so
	// its events keep arriving until the next refresh replaces it.
	e.mu.Lock()
	// The tracked set was rebuilt, so delayed checks for dropped channels have
	// nothing left to confirm.
	e.clearPendingOnlineLocked()

	if watching := e.channel; watching != nil {
		if _, exists := fresh[watching.ID]; !exists {
			// The watching channel takes precedence over a scanned one, so the
			// pool stays within its topic budget.
			if len(fresh) >= maxTrackedChannels {
				for id := range fresh {
					delete(fresh, id)

					break
				}
			}

			fresh[watching.ID] = *watching
		}
	}

	e.channels = fresh
	e.mu.Unlock()

	e.setTopics()

	e.log.Call("tracking %d channel(s) for drop progress", len(fresh))

	e.logUnwatchableCampaigns(campaignsToScan, candidates, fresh)
}

// unwatchableWarningLimit caps the lines one scan writes about campaigns it
// could not find a channel for: a person reads the top of the ranking, and a
// large inventory must not fill the log.
const unwatchableWarningLimit = 3

// strandedWarningAfter is how many scans in a row a campaign may end with no
// channel before the log says so. One scan is often a moment: a directory
// answers empty, a white-listed channel restarts its stream, and the channel
// pick finds one seconds later. A campaign that is still stranded after the
// next refresh is news, and a warning that fires on every transient is one a
// person learns to ignore.
const strandedWarningAfter = 2

// allowListAsked names how much of a campaign's allow list a scan asked about,
// so the line a stranded campaign writes says whether the list was cut to one
// batch.
func allowListAsked(total int) string {
	if total <= allowListLimit {
		return strconv.Itoa(total)
	}

	return "first " + strconv.Itoa(allowListLimit) + " of " + strconv.Itoa(total)
}

// logUnwatchableCampaigns names the campaigns of the ranking that a scan left
// with no channel to watch.
//
// It is the line that was missing when an event campaign was filtered out of
// every scan: the miner worked on another game, the reward never arrived, and
// nothing said why. It names the campaign, its game, how many channels the scan
// saw, and which of the three reasons left nothing, at the level a person reads
// by default.
func (e *Engine) logUnwatchableCampaigns(scanned []Campaign, candidates []campaignScan, kept map[string]Channel) {
	stranded := make(map[string]int, len(scanned))

	type warning struct {
		campaign Campaign
		entry    campaignScan
		count    int
	}

	warnings := make([]warning, 0, unwatchableWarningLimit)

	e.mu.Lock()

	for _, campaign := range scanned {
		var entry *campaignScan

		for index := range candidates {
			if candidates[index].campaign.ID == campaign.ID {
				entry = &candidates[index]

				break
			}
		}

		// A campaign whose scan failed has its own line, naming the game.
		if entry == nil || entry.err != nil {
			continue
		}

		watchable := false

		for _, channel := range entry.channels {
			if _, ok := kept[channel.ID]; ok {
				watchable = true

				break
			}
		}

		if watchable {
			continue
		}

		count := e.stranded[campaign.ID] + 1
		stranded[campaign.ID] = count

		if count < strandedWarningAfter || len(warnings) == unwatchableWarningLimit {
			continue
		}

		warnings = append(warnings, warning{campaign: campaign, entry: *entry, count: count})
	}

	e.stranded = stranded
	e.mu.Unlock()

	for _, item := range warnings {
		// Why a scan leaves nothing says which knob to turn. A white-listed
		// campaign was asked about its own channels, and the directory was not
		// consulted at all; a plain campaign was asked through the directory;
		// and channels that were found and then dropped are the available drops
		// check's.
		reason := "the directory named none"

		switch {
		case len(item.campaign.AllowChannels) > 0 && len(item.entry.channels) > 0:
			reason = "the available drops check removed them"
		case len(item.campaign.AllowChannels) > 0:
			reason = "none of the " + allowListAsked(len(item.campaign.AllowChannels)) + " white-listed channel(s) were live"
		}

		e.log.Warn("no channel to watch %s (%s); %d scan(s) in a row, %s; the drop cannot progress",
			item.campaign.Name, item.campaign.Game.Name, item.count, reason)
	}
}

// logUnfinishableCampaigns names the campaigns this refresh had to leave
// because their remaining minutes no longer fit before their window closes.
//
// Without the line the miner looks idle for no reason: it stops working on a
// campaign and moves to another, and nothing says the first one ran out of time.
// A refresh runs every minute, so the line is written once per campaign until it
// can finish again or leaves the inventory.
func (e *Engine) logUnfinishableCampaigns(held *Campaign, manual string, campaigns []Campaign, now time.Time) {
	type warning struct {
		campaign Campaign
		reason   string
	}

	warnings := make([]warning, 0, 2)

	e.mu.Lock()

	// A campaign that can finish again, or is gone from the inventory, is
	// forgotten, so a later stall of the same campaign is news again.
	warned := make(map[string]bool, len(e.unfinishable))
	for _, campaign := range campaigns {
		if e.unfinishable[campaign.ID] && !campaign.Finishable(now) {
			warned[campaign.ID] = true
		}
	}

	add := func(id, reason string) {
		if id == "" || warned[id] {
			return
		}

		campaign, ok := campaignByID(campaigns, id)

		// A campaign that ended is the log's other news, and one that still
		// fits is not news at all.
		if !ok || !now.Before(campaign.EndsAt) || campaign.Finishable(now) {
			return
		}

		warned[id] = true

		warnings = append(warnings, warning{campaign: campaign, reason: reason})
	}

	if held != nil {
		add(held.ID, "the campaign being mined")
	}

	add(manual, "the manual pick")

	e.unfinishable = warned
	e.mu.Unlock()

	for _, item := range warnings {
		drop, needed, ok := item.campaign.cheapestDrop()
		if !ok {
			continue
		}

		e.log.Warn("%s cannot finish: %s (%s) needs %d minute(s) and the drop %s has %d minute(s) left; working on another campaign",
			item.reason, item.campaign.Name, item.campaign.Game.Name, needed, drop.Name,
			max(int(drop.EndsAt.Sub(now).Minutes()), 0))
	}
}

// scanCache is what one channel scan already learned from Twitch. A game's
// directory is the same for every campaign of that game, and a channel's
// available drops are a fact about the channel, so a scan asks each once. An
// entry lives as long as the scan and is never read by a later one.
type scanCache struct {
	directories map[string][]Channel // by game slug
	// available holds the campaign IDs Twitch lists for a channel, by channel
	// ID. A channel missing here was not asked, or the batch gave no answer for
	// it.
	available map[string][]string
	// asked holds every channel the scan has asked about, so a channel costs one
	// entry of one batch and an answer Twitch refused is not asked for again
	// inside the same scan.
	asked map[string]bool
	// unanswered holds the login of every channel Twitch gave no answer for, so
	// the scan logs them once and does not report them as channels that pay out
	// nothing.
	unanswered []string
}

func newScanCache() *scanCache {
	return &scanCache{
		directories: map[string][]Channel{},
		available:   map[string][]string{},
		asked:       map[string]bool{},
	}
}

// loadAvailable asks Twitch which campaigns the given channels pay out, twenty
// per request. A failed request is the error, and the channels it covered stay
// unanswered: the answers of the batches beside it still count.
func (c *scanCache) loadAvailable(ctx context.Context, client *Client, channels []Channel) error {
	pending := make([]string, 0, len(channels))
	logins := make(map[string]string, len(channels))

	for _, channel := range channels {
		if channel.ID == "" || c.asked[channel.ID] {
			continue
		}

		c.asked[channel.ID] = true
		pending = append(pending, channel.ID)
		logins[channel.ID] = channel.Login
	}

	if len(pending) == 0 {
		return nil
	}

	answers, err := client.AvailableDropsMany(ctx, pending)

	for _, id := range pending {
		ids, answered := answers[id]
		switch {
		case answered:
			c.available[id] = ids
		case err == nil:
			// A channel the failed request carried is not reported as one that
			// pays out nothing; the failure line covers the whole batch.
			c.unanswered = append(c.unanswered, logins[id])
		}
	}

	return err
}

// takeUnanswered returns the channels Twitch gave no answer for since the last
// call, so one line names each of them once.
func (c *scanCache) takeUnanswered() []string {
	out := c.unanswered
	c.unanswered = nil

	return out
}

// campaignsFor returns the campaigns Twitch lists for the channel, and whether
// it answered at all. A refused batch leaves no entry, which is not the same
// answer as an empty list.
func (c *scanCache) campaignsFor(channelID string) ([]string, bool) {
	ids, answered := c.available[channelID]

	return ids, answered
}

// allowListLimit is how many channels of an allow list one ask covers: one
// GraphQL batch, which StreamsMany sends as a single request. A longer list is
// asked down to one batch, because a scan runs every minute and an event can
// name hundreds of channels; the warning a stranded campaign writes names the
// size it asked about, so a cut list is visible instead of silent.
const allowListLimit = gqlBatchSize

// scanCandidates returns a few campaigns with the live channels each can be
// earned on: the channels it names, or the busiest channels of its game. It
// leaves the available drops check to the caller, so a scan pays for one batch
// instead of one request per campaign.
//
// The requests of the row travel together; every answer is written back into
// that campaign's own slot, and the campaigns of one game share the single walk.
func (e *Engine) scanCandidates(ctx context.Context, client *Client, campaigns []Campaign, scan *scanCache) []campaignScan {
	out := make([]campaignScan, len(campaigns))
	for index, campaign := range campaigns {
		out[index] = campaignScan{campaign: campaign}
	}

	var (
		jobs     []func()
		walked   []string // the slug behind each queued walk
		paths    [][]Channel
		walkErrs []error
		walkAt   = map[string]int{} // a slug to the slot of its walk
	)

	for index, campaign := range campaigns {
		if len(campaign.AllowChannels) > 0 {
			index := index

			jobs = append(jobs, func() {
				out[index].channels, out[index].err = e.allowedLiveChannels(ctx, client, campaign)
			})

			continue
		}

		slug := campaign.Game.Slug
		if slug == "" {
			continue
		}

		// A game this scan already walked costs nothing, and the campaigns of one
		// game share the one walk, because the directory is the expensive half.
		if _, held := scan.directories[slug]; held {
			continue
		}

		if _, queued := walkAt[slug]; queued {
			continue
		}

		at := len(walked)
		walkAt[slug] = at
		walked = append(walked, slug)
		paths = append(paths, nil)
		walkErrs = append(walkErrs, nil)

		jobs = append(jobs, func() {
			paths[at], walkErrs[at] = e.gameWalk(ctx, client, slug)
		})
	}

	runScanJobs(ctx, jobs)

	// The cache is filled here, on the scan's own goroutine, so a walk that
	// failed is remembered as a failure of its game and not of each campaign.
	for at, slug := range walked {
		if walkErrs[at] == nil {
			scan.directories[slug] = paths[at]
		}
	}

	for index, campaign := range campaigns {
		slug := campaign.Game.Slug

		if len(campaign.AllowChannels) > 0 || slug == "" {
			continue
		}

		if channels, held := scan.directories[slug]; held {
			out[index].channels = campaignGameChannels(campaign, channels)

			continue
		}

		out[index].err = walkErrs[walkAt[slug]]
	}

	return out
}

// gameWalk is the scan's copy of a game's directory: the live channels, busiest
// first, cut to the three a campaign is earned on.
func (e *Engine) gameWalk(ctx context.Context, client *Client, slug string) ([]Channel, error) {
	channels, err := client.GameDirectory(ctx, slug, 20)
	if err != nil {
		return nil, err
	}

	sort.SliceStable(channels, func(i, j int) bool {
		return channels[i].Viewers > channels[j].Viewers
	})

	if len(channels) > 3 {
		channels = channels[:3]
	}

	return channels, nil
}

// campaignGameChannels is the directory answer one campaign sees. The directory
// is shared between the campaigns of one game, so the game is written on a copy.
func campaignGameChannels(campaign Campaign, channels []Channel) []Channel {
	out := make([]Channel, len(channels))
	for index := range channels {
		out[index] = channels[index]
		out[index].Game = campaign.Game
	}

	return out
}

// allowedLiveChannels returns the channels of the campaign's allow list that
// Twitch reports live, in one request for the batch it asks about.
func (e *Engine) allowedLiveChannels(ctx context.Context, client *Client, campaign Campaign) ([]Channel, error) {
	candidates := campaign.AllowChannels
	if len(candidates) > allowListLimit {
		candidates = candidates[:allowListLimit]
	}

	logins := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		logins = append(logins, candidate.Login)
	}

	streams, err := client.StreamsMany(ctx, logins)
	if err != nil {
		return nil, err
	}

	out := make([]Channel, 0, len(candidates))
	for _, candidate := range candidates {
		channel, live := streams[strings.ToLower(candidate.Login)]
		if !live || !channel.Online {
			continue
		}

		// The answer carries the channel's own game; the campaign's game decides
		// whether the channel earns it.
		channel.Game = campaign.Game
		channel.ACL = true

		out = append(out, channel)
	}

	return out, nil
}

// loadAvailable fills the scan's available drops answers for the given channels
// and logs the ones Twitch did not answer for. With the check off nothing is
// asked, so a channel keeps its place for free.
func (e *Engine) loadAvailable(ctx context.Context, client *Client, channels []Channel, scan *scanCache) {
	if !e.Settings().AvailableDropsCheck || len(channels) == 0 {
		return
	}

	if err := scan.loadAvailable(ctx, client, channels); err != nil {
		e.log.Warn("available drops check failed: %s", err.Error())
	}

	if unanswered := scan.takeUnanswered(); len(unanswered) > 0 {
		e.log.Warn("available drops check answered nothing for %d channel(s): %s",
			len(unanswered), joinComma(unanswered))
	}
}

// filterPaying keeps the channels a campaign can be watched on.
//
// A campaign with no allow list was scanned through its game's directory, and
// that request already carries the drops filter: Twitch answers it only for
// channels streaming the game with drops enabled. Asking every one of them
// which campaigns it pays out, and dropping it unless the answer names this one,
// emptied whole event campaigns: Twitch does not name an event campaign per
// channel, so a category with hundreds of live channels answered "nobody
// streams this" and the drop was missed in silence.
//
// An allow list is a different question. Those channels do not come from a
// drops filtered directory, so the check decides, and it asks what upstream
// asks: does the channel pay out any campaign this scan could earn there.
func (e *Engine) filterPaying(campaign Campaign, channels []Channel, scan *scanCache, earnable []Campaign) []Channel {
	if !e.Settings().AvailableDropsCheck || len(campaign.AllowChannels) == 0 {
		return channels
	}

	kept := make([]Channel, 0, len(channels))

	for _, channel := range channels {
		ids, answered := scan.campaignsFor(channel.ID)

		// A refused batch is not a channel that pays nothing: it has its own
		// line, and a check that failed must not empty the scan.
		if !answered {
			kept = append(kept, channel)

			continue
		}

		if e.paysAny(ids, earnable, channel) {
			kept = append(kept, channel)
		}
	}

	return kept
}

// paysAny reports whether the channel's answer names a campaign this scan could
// earn on that channel.
func (e *Engine) paysAny(ids []string, earnable []Campaign, channel Channel) bool {
	for _, id := range ids {
		campaign, ok := campaignByID(earnable, id)
		if ok && e.channelEarns(channel, campaign) {
			return true
		}
	}

	return false
}

// refresh fetches the inventory, claims finished drops, and selects the
// campaign to work on.
func (e *Engine) refresh(ctx context.Context, client *Client) error {
	inventory, err := e.fetchInventory(ctx, client)
	if err != nil {
		return err
	}

	claimed := e.claimFinished(ctx, client, inventory.Campaigns)

	granted := e.grantedSinceInventory(inventory.Campaigns)
	for _, event := range granted {
		e.log.Info("drop granted: %s (%s)", event.DropName, event.Game)
	}

	total := claimed + len(granted)
	if total > 0 {
		e.noteClaims(total)
	}

	// A refresh forgives a drop that ran over its minutes, because Twitch may
	// have confirmed it in the meantime.
	for index := range inventory.Campaigns {
		for dropIndex := range inventory.Campaigns[index].Drops {
			inventory.Campaigns[index].Drops[dropIndex].OverrunMinutes = 0
		}
	}

	// A claim may have landed while the inventory was in flight, on the
	// websocket's goroutine, and the copy fetched before it still says the drop
	// is earnable. Ranking that copy would work the interval on a drop Twitch
	// has already granted.
	reconcile(inventory.Campaigns, e.claimedSnapshot())

	ranked := e.rankedCampaigns(inventory.Campaigns)

	// The scan walks only the campaigns that can progress within the hour: one
	// that starts later cannot pass a minute now, and its directory walk is time
	// a refresh does not have. The ranking itself is untouched, so the dashboard
	// and the campaign pick still see every earnable campaign.
	scanned := campaignsWithin(ranked, time.Now(), scanWindow)
	e.log.Info("channel scan: %d of %d campaign(s) can progress within %d minute(s)",
		len(scanned), len(ranked), int(scanWindow.Minutes()))

	// The tracked set is rebuilt before the campaign is chosen, because a
	// campaign can take the miner over only when a channel of this scan can
	// play it.
	e.gatherChannels(ctx, client, scanned)

	campaign, drop, hold := e.pickCampaign(inventory.Campaigns)

	e.mu.Lock()
	// The campaign this refresh replaces and the pick it may have to drop are
	// read before either is overwritten, because the warning below names them.
	previous, manual := e.campaign, e.manualCampaign

	// A manual switch may have landed while the inventory was in flight. It
	// outranks the ranking, so this refresh must not replace it.
	if held, heldDrop, ok := e.manualSelectionLocked(ranked, time.Now()); ok {
		campaign, drop = &held, &heldDrop
		hold = manualHoldReason(ranked, held.ID)
	}

	e.campaigns = inventory.Campaigns
	e.ranked = ranked
	e.rewardImages = inventory.RewardImages
	e.campaign = campaign
	e.drop = drop
	e.holdReason = hold
	e.lastRefresh = time.Now()
	e.lastError = ""
	if campaign != nil {
		e.detail = fmt.Sprintf("working on %s", campaign.Game.Name)
	} else {
		e.detail = "no campaign available"
	}
	e.mu.Unlock()

	e.logUnfinishableCampaigns(previous, manual, inventory.Campaigns, time.Now())

	if campaign != nil {
		e.log.Info("campaign selected: %s (%s), %d minute(s) remaining",
			campaign.Name, campaign.Game.Name, campaign.RemainingMinutes())
	} else {
		e.log.Info("no campaign can be progressed right now")
	}

	return nil
}

// fetchInventory asks Twitch for the inventory and announces it.
func (e *Engine) fetchInventory(ctx context.Context, client *Client) (Inventory, error) {
	e.setState(StateFetching, "fetching campaigns")
	e.log.Info("fetching inventory")

	inventory, err := client.FetchInventory(ctx)
	if err != nil {
		return Inventory{}, err
	}

	e.log.Info("inventory: %d campaign(s)", len(inventory.Campaigns))

	if inventory.SkippedDetails > 0 {
		e.log.Warn("%d campaign detail(s) were unavailable and were skipped", inventory.SkippedDetails)
	}

	return inventory, nil
}

// campaignsWithin returns the campaigns of a ranking that can pass a minute of
// watch before the window ends, which is the list a channel scan walks.
func campaignsWithin(campaigns []Campaign, now time.Time, window time.Duration) []Campaign {
	deadline := now.Add(window)

	out := make([]Campaign, 0, len(campaigns))
	for _, campaign := range campaigns {
		if campaign.CanProgressWithin(now, deadline) {
			out = append(out, campaign)
		}
	}

	return out
}

// grantedSinceInventory reports the drops that became claimed since the last
// refresh and emits them through onClaim. A drop seen for the first time is
// recorded as a baseline, not reported, so a restart does not replay history.
func (e *Engine) grantedSinceInventory(campaigns []Campaign) []ClaimEvent {
	e.mu.Lock()
	previous := e.previousClaimed
	state := make(map[string]bool, len(previous))

	var events []ClaimEvent

	for _, campaign := range campaigns {
		for _, drop := range campaign.Drops {
			state[drop.ID] = drop.Claimed

			wasClaimed, seen := previous[drop.ID]
			if !seen || wasClaimed || !drop.Claimed {
				continue
			}

			if !e.markClaimedLocked(drop.ID) {
				continue
			}

			events = append(events, ClaimEvent{
				DropID:     drop.ID,
				DropName:   drop.Name,
				CampaignID: campaign.ID,
				Game:       campaign.Game.Name,
				Rewards:    drop.Rewards(),
				ClaimedAt:  time.Now().UTC(),
			})
		}
	}

	e.previousClaimed = state
	e.mu.Unlock()

	for _, event := range events {
		e.emitClaim(event)
	}

	return events
}

// emitClaim hands a claim to the application. A panic there must not kill the
// mining loop, so it is recovered and logged.
func (e *Engine) emitClaim(event ClaimEvent) {
	if e.onClaim == nil {
		return
	}

	defer func() {
		if recovered := recover(); recovered != nil {
			e.log.Error("claim handler panicked: %v", recovered)
		}
	}()

	e.onClaim(event)
}

// ProgressReported applies minutes Twitch pushed over the websocket, so the
// dashboard does not wait for the next refresh.
func (e *Engine) ProgressReported(dropID string, current, required int) {
	e.mu.Lock()
	defer e.mu.Unlock()

	for index := range e.campaigns {
		for dropIndex := range e.campaigns[index].Drops {
			drop := &e.campaigns[index].Drops[dropIndex]
			if drop.ID != dropID || drop.CurrentMinutes == current {
				continue
			}

			drop.CurrentMinutes = current
			if required > 0 {
				drop.RequiredMinutes = required
			}

			// Twitch counted the drop, so it is not overrunning any more.
			drop.OverrunMinutes = 0

			e.log.Call("Drop progress from websocket: %s (%s, %d/%d)",
				drop.Name, e.campaigns[index].Game.Name, current, drop.RequiredMinutes)

			if e.drop != nil && e.drop.ID == dropID {
				copied := *drop
				e.drop = &copied
			}

			return
		}
	}
}

// ClaimIDReported claims a drop whose claim ID Twitch pushed over the
// websocket.
func (e *Engine) ClaimIDReported(dropID, claimID string) {
	client := e.Client()
	if client == nil || claimID == "" {
		return
	}

	if !e.markClaimed(dropID) {
		return
	}

	event, found := e.claimEvent(dropID)
	if !found {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	ok, err := client.ClaimDrop(ctx, claimID)
	if err != nil {
		e.unmarkClaimed(dropID)
		e.log.Warn("claim from websocket failed: %s", err.Error())

		return
	}

	if !ok {
		e.unmarkClaimed(dropID)

		return
	}

	e.markClaimedInInventory(dropID)
	e.noteClaims(1)
	e.log.Info("claimed drop: %s (%s)", event.DropName, event.Game)
	e.emitClaim(event)
	e.sendBeatAfterClaim()
}

// sendBeatAfterClaim sends a watch payload once Twitch has had time to move the
// channel to its next drop. The claim arrives on the websocket's own goroutine,
// so the wait runs on one of its own and the connection is free at once. Only
// the channel that was being watched is beaten, and not a stopped engine: the
// claim can finish the campaign or move the miner elsewhere.
func (e *Engine) sendBeatAfterClaim() {
	channel := e.watchingChannel()
	if channel == nil {
		return
	}

	watched := channel.ID

	go func() {
		timer := time.NewTimer(e.claimBeatDelay)
		defer timer.Stop()

		<-timer.C

		if e.Stopped() {
			return
		}

		current := e.watchingChannel()
		if current == nil || current.ID != watched {
			return
		}

		client := e.Client()
		if client == nil {
			return
		}

		ctx, cancel := context.WithTimeout(e.runContext(), 30*time.Second)
		defer cancel()

		e.log.Call("sending a watch payload after the claim so the next drop starts")

		if err := e.sendBeat(ctx, client, *current); err != nil {
			e.log.Warn("watch payload after the claim failed for %s: %s", current.DisplayName, err.Error())
		}
	}()
}

// NotificationReceived handles a reminder that Twitch sends when a reward is
// ready. Deleting the notification stops Twitch sending it again.
func (e *Engine) NotificationReceived(id, kind string) {
	switch kind {
	case "user_drop_reward_reminder_notification",
		"quests_viewer_reward_campaign_earned_emote":
	default:
		return
	}

	e.log.Info("Twitch reports a ready drop, refreshing the inventory")

	// Force the next step to refresh, so claimFinished runs now.
	e.mu.Lock()
	e.lastRefresh = time.Time{}
	e.mu.Unlock()

	e.Kick()

	client := e.Client()
	if client == nil || id == "" {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := client.DeleteNotification(ctx, id); err != nil {
		e.log.Warn("could not delete the notification: %s", err.Error())
	}
}

// ChannelState applies a channel going online, going offline, or a viewer
// count change. The engine only re-picks a channel when the change matters.
func (e *Engine) ChannelState(channel Channel) {
	e.mu.Lock()
	known, exists := e.channels[channel.ID]
	if !exists {
		e.mu.Unlock()

		return
	}

	if !channel.Online {
		e.cancelPendingOnlineLocked(channel.ID)

		known.Online = false
		known.Viewers = 0
		e.channels[channel.ID] = known

		watching := e.channel
		watchingThis := watching != nil && watching.ID == channel.ID
		e.mu.Unlock()

		if watchingThis {
			e.log.Info("%s went offline, picking another channel", known.DisplayName)
			e.requestSwitch()
		}

		return
	}

	if known.Online {
		// The channel is already live, so the event only refreshes the viewer
		// count; a stream-up for it is not news.
		if channel.Viewers > 0 {
			known.Viewers = channel.Viewers
			e.channels[channel.ID] = known
		}

		e.mu.Unlock()

		return
	}

	// stream-up arrives before the stream is live, so wait and confirm it.
	if e.pendingOnline[channel.ID] == nil {
		e.pendingOnline[channel.ID] = time.AfterFunc(e.onlineDelay, func() {
			e.confirmOnline(channel.ID)
		})
	}
	e.mu.Unlock()
}

// cancelPendingOnlineLocked stops the delayed check for a channel. e.mu is held.
func (e *Engine) cancelPendingOnlineLocked(id string) {
	if timer, ok := e.pendingOnline[id]; ok {
		timer.Stop()
		delete(e.pendingOnline, id)
	}
}

// clearPendingOnlineLocked stops every delayed check. e.mu is held.
func (e *Engine) clearPendingOnlineLocked() {
	for id, timer := range e.pendingOnline {
		timer.Stop()
		delete(e.pendingOnline, id)
	}
}

// confirmOnline re-checks a channel onlineDelay after its stream-up event and
// applies what Twitch reports, so a stream that is still warming up does not
// win the channel pick.
func (e *Engine) confirmOnline(id string) {
	e.mu.Lock()
	channel, found := e.channels[id]
	if !found || channel.Online {
		delete(e.pendingOnline, id)
		e.mu.Unlock()

		return
	}
	e.mu.Unlock()

	client := e.Client()
	if client == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	fresh, err := client.ChannelStream(ctx, channel.Login)
	if err != nil {
		e.log.Warn("stream check for %s failed: %s", channel.DisplayName, err.Error())
		e.mu.Lock()
		delete(e.pendingOnline, id)
		e.mu.Unlock()

		return
	}

	// The fetch answered with the channel's own identity; the tracked ID is
	// the one the topics use.
	fresh.ID = id

	e.mu.Lock()
	known, found := e.channels[id]
	if !found {
		e.mu.Unlock()

		return
	}

	delete(e.pendingOnline, id)

	known.Online = fresh.Online
	known.Viewers = fresh.Viewers
	if fresh.Game.ID != "" || fresh.Game.Slug != "" {
		known.Game = fresh.Game
	}

	if fresh.DisplayName != "" {
		known.DisplayName = fresh.DisplayName
	}

	e.channels[id] = known

	watching := e.channel
	watchingThis := watching != nil && watching.ID == id
	manual := e.manualCampaign != "" && e.campaign != nil && e.manualCampaign == e.campaign.ID
	e.mu.Unlock()

	if watchingThis && !known.Online {
		e.log.Info("%s never went live, picking another channel", known.DisplayName)
		e.requestSwitch()

		return
	}

	if watchingThis || !known.Online {
		return
	}

	if watching == nil {
		e.log.Info("%s is online, picking a channel", known.DisplayName)
		e.requestSwitch()

		return
	}

	if manual {
		return
	}

	// A game higher in the priority list can take over at once. Viewers and
	// the allow-list flag cannot: a busier stream going live is not news worth
	// abandoning the campaign already being mined for.
	if e.channelOutranks(known, *watching) {
		e.log.Info("%s is online and outranks %s", known.DisplayName, watchingName(watching))
		e.requestSwitch()
	}
}

func watchingName(watching *Channel) string {
	if watching == nil {
		return "nothing"
	}

	return watching.DisplayName
}

// ChannelGame applies a channel switching to another game. A channel that no
// longer plays the mined game cannot earn drops, so the engine leaves it.
func (e *Engine) ChannelGame(channel Channel) {
	e.mu.Lock()
	known, exists := e.channels[channel.ID]
	if !exists {
		e.mu.Unlock()

		return
	}

	changed := known.Game.ID != channel.Game.ID
	// The event carries the game name and ID but no slug, so the slug is left
	// empty and the channel stops earning until the next refresh re-gathers it.
	known.Game = Game{ID: channel.Game.ID, Name: channel.Game.Name}
	e.channels[channel.ID] = known

	watching := e.channel
	mined := watching != nil && watching.ID == channel.ID
	e.mu.Unlock()

	if changed && mined {
		e.log.Info("%s now plays %s, picking another channel", known.DisplayName, known.Game.Name)
		e.requestSwitch()
	}
}

// channelBetter reports whether a is the better channel for the campaign being
// picked: the game's place in the priority list first, then a channel an
// allowed-channel campaign names, then the viewer count. It chooses a channel
// inside a campaign; it is not a reason to leave a working one.
func (e *Engine) channelBetter(a, b Channel) bool {
	settings := e.Settings()

	rankA := priorityRank(settings.Priority, a.Game.Name)
	rankB := priorityRank(settings.Priority, b.Game.Name)
	if rankA != rankB {
		return rankA < rankB
	}

	if a.ACL != b.ACL {
		return a.ACL
	}

	return a.Viewers > b.Viewers
}

// channelOutranks reports whether a should take over from b because its game
// is higher in the user's priority list. Viewers and the allow-list flag are
// ignored: neither makes this channel earn a campaign the watched one cannot,
// and using them made a busy stream going live move the current campaign.
func (e *Engine) channelOutranks(a, b Channel) bool {
	settings := e.Settings()

	return priorityRank(settings.Priority, a.Game.Name) <
		priorityRank(settings.Priority, b.Game.Name)
}

// Channels returns the tracked channels, live ones first and then by viewers.
func (e *Engine) Channels() []Channel {
	e.mu.RLock()
	defer e.mu.RUnlock()

	channels := make([]Channel, 0, len(e.channels))
	for _, channel := range e.channels {
		channels = append(channels, channel)
	}

	sort.SliceStable(channels, func(i, j int) bool {
		if channels[i].Online != channels[j].Online {
			return channels[i].Online
		}

		if channels[i].Viewers != channels[j].Viewers {
			return channels[i].Viewers > channels[j].Viewers
		}

		return channels[i].DisplayName < channels[j].DisplayName
	})

	return channels
}

// RewardImages returns the images of the rewards the account was granted, by
// reward name, as the last refresh read them. It is a copy, so a caller reads
// it while the next refresh replaces the engine's own.
func (e *Engine) RewardImages() map[string]string {
	e.mu.RLock()
	defer e.mu.RUnlock()

	images := make(map[string]string, len(e.rewardImages))
	for name, image := range e.rewardImages {
		images[name] = image
	}

	return images
}

// SetRewardImages installs the images a claim row joins by reward name, as a
// refresh does. A test that does not run a refresh calls it.
func (e *Engine) SetRewardImages(images map[string]string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.rewardImages = images
}

// WatchChannel switches to a tracked channel by ID or login.
func (e *Engine) WatchChannel(id string) error {
	lookup := strings.TrimSpace(id)
	if lookup == "" {
		return ErrChannelUnknown
	}

	// The write lock keeps a refresh from replacing the channel set between the
	// checks and the switch.
	e.mu.Lock()

	channel, known := e.channels[lookup]
	if !known {
		for _, candidate := range e.channels {
			if strings.EqualFold(candidate.Login, lookup) || strings.EqualFold(candidate.DisplayName, lookup) {
				channel, known = candidate, true

				break
			}
		}
	}

	if !known {
		e.mu.Unlock()

		return ErrChannelUnknown
	}

	if !channel.Online {
		e.mu.Unlock()

		return ErrChannelOffline
	}

	now := time.Now()

	for _, campaign := range e.ranked {
		if !e.channelEarns(channel, campaign) {
			continue
		}

		drop, ok := campaign.EarnableDrop(now)
		if !ok {
			continue
		}

		selected := campaign

		e.channel = &channel
		e.campaign = &selected
		e.drop = &drop
		e.clearProgressMissesLocked()
		e.switchRequested = false
		e.manualCampaign = selected.ID
		e.holdReason = manualHoldReason(e.ranked, selected.ID)
		e.mu.Unlock()

		e.log.Info("manual switch to %s (%s) for %s", channel.DisplayName, campaign.Game.Name, campaign.Name)
		e.Kick()

		return nil
	}

	e.mu.Unlock()

	return ErrChannelNoCampaign
}

// requestSwitch asks the loop to re-pick a channel.
func (e *Engine) requestSwitch() {
	e.mu.Lock()
	e.switchRequested = true
	e.mu.Unlock()

	e.Kick()
}

// takeSwitchRequest reports whether a live event asked for a new channel.
func (e *Engine) takeSwitchRequest() bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.switchRequested {
		return false
	}

	e.switchRequested = false

	return true
}

// channelIDs returns the IDs of the tracked channels, sorted.
func (e *Engine) channelIDs() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return e.channelIDsLocked()
}

// channelIDsLocked returns the tracked channel IDs. e.mu is held.
func (e *Engine) channelIDsLocked() []string {
	ids := make([]string, 0, len(e.channels))
	for id := range e.channels {
		ids = append(ids, id)
	}

	sort.Strings(ids)

	return ids
}

// claimEvent builds the claim event for a drop in the current inventory.
func (e *Engine) claimEvent(dropID string) (ClaimEvent, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	for _, campaign := range e.campaigns {
		for _, drop := range campaign.Drops {
			if drop.ID != dropID {
				continue
			}

			return ClaimEvent{
				DropID:     drop.ID,
				DropName:   drop.Name,
				CampaignID: campaign.ID,
				Game:       campaign.Game.Name,
				Rewards:    drop.Rewards(),
				ClaimedAt:  time.Now().UTC(),
			}, true
		}
	}

	return ClaimEvent{}, false
}

// markClaimedInInventory records a claim the websocket reported, so the
// dashboard shows the drop as claimed.
func (e *Engine) markClaimedInInventory(dropID string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	for index := range e.campaigns {
		for dropIndex := range e.campaigns[index].Drops {
			drop := &e.campaigns[index].Drops[dropIndex]
			if drop.ID != dropID {
				continue
			}

			drop.Claimed = true
			drop.CurrentMinutes = drop.RequiredMinutes
			drop.OverrunMinutes = 0

			if e.drop != nil && e.drop.ID == dropID {
				e.drop = nil
				e.rechooseAfterClaimLocked(time.Now())
			}

			return
		}
	}
}

// rechooseAfterClaim replaces the campaign a websocket claim took the last
// earnable drop from with the best campaign the ranking still offers, so a
// claim does not leave the miner with nothing to mine. The campaign it reads is
// the inventory's copy: the claim just rewrote that one, and the copy the engine
// holds still says the drop is earnable. e.mu is held.
func (e *Engine) rechooseAfterClaimLocked(now time.Time) {
	if e.campaign == nil {
		return
	}

	finished := e.campaign.ID

	held, ok := e.inventoryCampaignLocked(finished)
	if !ok {
		return
	}

	if drop, ok := held.EarnableDrop(now); ok {
		selected := held

		e.campaign = &selected
		e.drop = &drop

		return
	}

	e.drop = nil
	e.holdReason = ""

	for _, ranked := range e.ranked {
		if ranked.ID == finished {
			continue
		}

		campaign, ok := e.inventoryCampaignLocked(ranked.ID)
		if !ok {
			continue
		}

		if drop, ok := campaign.EarnableDrop(now); ok {
			selected := campaign

			e.campaign = &selected
			e.drop = &drop

			e.log.Info("the claim finished %s, moving to %s (%s)",
				finished, campaign.Name, campaign.Game.Name)

			return
		}
	}

	// Nothing else can be earned, so the loop's own check idles until the next
	// refresh picks up whatever Twitch reports then.
	e.campaign = nil
}

// inventoryCampaignLocked returns the inventory's copy of a campaign, which is
// the one the engine rewrites when a claim or a beat changes a drop. e.mu is
// held.
func (e *Engine) inventoryCampaignLocked(id string) (Campaign, bool) {
	for _, campaign := range e.campaigns {
		if campaign.ID == id {
			return campaign, true
		}
	}

	return Campaign{}, false
}

// reconcile writes the claims the engine recorded while an inventory was in
// flight back onto it. The inventory was fetched before the claim, so its copy
// still says the drop is earnable: ranking it as it stands offers a drop Twitch
// has already granted, and the miner would spend the interval on a drop it
// cannot earn. The claims to apply are a snapshot, because the ranking runs
// outside the engine's lock.
func reconcile(campaigns []Campaign, claimed map[string]bool) {
	for index := range campaigns {
		for dropIndex := range campaigns[index].Drops {
			drop := &campaigns[index].Drops[dropIndex]

			if !claimed[drop.ID] {
				continue
			}

			drop.Claimed = true
			drop.CurrentMinutes = drop.RequiredMinutes
			drop.OverrunMinutes = 0
		}
	}
}

// claimedSnapshot returns the drop IDs the engine has claimed, as a copy, so a
// caller outside the lock reads one consistent set.
func (e *Engine) claimedSnapshot() map[string]bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	out := make(map[string]bool, len(e.claimedIDs))
	for id := range e.claimedIDs {
		out[id] = true
	}

	return out
}

// markClaimedLocked reserves a drop ID while e.mu is held.
func (e *Engine) markClaimedLocked(dropID string) bool {
	if dropID == "" {
		return true
	}

	if e.claimedIDs[dropID] {
		return false
	}

	e.claimedIDs[dropID] = true

	return true
}

// claimFinished claims every drop Twitch reports as ready.
func (e *Engine) claimFinished(ctx context.Context, client *Client, campaigns []Campaign) int {
	now := time.Now()
	claimed := 0

	for _, campaign := range campaigns {
		for _, drop := range campaign.Drops {
			// Never invent a claim ID. CanClaim needs the one Twitch issued and
			// an open claim window.
			if !drop.CanClaim(now) {
				continue
			}

			if !e.markClaimed(drop.ID) {
				continue
			}

			ok, err := client.ClaimDrop(ctx, drop.ClaimID)
			if err != nil {
				e.unmarkClaimed(drop.ID)
				e.log.Error("claim %s failed: %s", drop.Name, err.Error())

				continue
			}

			if !ok {
				e.unmarkClaimed(drop.ID)

				continue
			}

			claimed++
			e.log.Info("claimed drop: %s (%s)", drop.Name, campaign.Game.Name)

			e.emitClaim(ClaimEvent{
				DropID:     drop.ID,
				DropName:   drop.Name,
				CampaignID: campaign.ID,
				Game:       campaign.Game.Name,
				Rewards:    drop.Rewards(),
				ClaimedAt:  time.Now().UTC(),
			})
		}
	}

	return claimed
}

// markClaimed reserves a drop ID, so a refresh or a re-login cannot claim and
// count the same drop twice. It reports false when the drop was already claimed.
func (e *Engine) markClaimed(dropID string) bool {
	if dropID == "" {
		return true
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if e.claimedIDs[dropID] {
		return false
	}

	e.claimedIDs[dropID] = true

	return true
}

// unmarkClaimed releases a reservation after a failed claim attempt.
func (e *Engine) unmarkClaimed(dropID string) {
	if dropID == "" {
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	delete(e.claimedIDs, dropID)
}

func (e *Engine) noteClaims(count int) {
	today := time.Now().Format(time.DateOnly)

	e.mu.Lock()
	defer e.mu.Unlock()

	if e.claimedDay != today {
		e.claimedDay = today
		e.claimedToday = 0
	}

	e.claimedTotal += count
	e.claimedToday += count
}

// priorityRank returns the index of name in list, or one past the end when the
// list does not name it. A smaller rank is a higher priority.
func priorityRank(list []string, name string) int {
	for index, entry := range list {
		if entry == name {
			return index
		}
	}

	return len(list) + 1
}

// rankedCampaigns returns the campaigns that can be earned right now, ordered
// by the priority list and then by the settings' mode.
func (e *Engine) rankedCampaigns(campaigns []Campaign) []Campaign {
	now := time.Now()
	settings := e.Settings()

	earnable := make([]Campaign, 0, len(campaigns))
	for _, campaign := range campaigns {
		if campaign.Game.Name == "" || !campaign.CanEarn(now) {
			continue
		}

		// A campaign that cannot pay out for this account is never mined, so
		// time is not spent on rewards that will not arrive.
		if !campaign.Eligible(settings.EnableBadgesEmotes) {
			continue
		}

		if contains(settings.Exclude, campaign.Game.Name) {
			continue
		}

		if settings.PriorityOnly && !contains(settings.Priority, campaign.Game.Name) {
			continue
		}

		earnable = append(earnable, campaign)
	}

	sort.SliceStable(earnable, func(i, j int) bool {
		left, right := earnable[i], earnable[j]

		leftRank := priorityRank(settings.Priority, left.Game.Name)
		rightRank := priorityRank(settings.Priority, right.Game.Name)
		if leftRank != rightRank {
			return leftRank < rightRank
		}

		if settings.PriorityMode == PriorityLowAvailability {
			leftSlack, leftHas := left.tightestSlack(now)
			rightSlack, rightHas := right.tightestSlack(now)

			// A campaign with nothing left to earn has no slack to rank by, so it
			// ranks after one that still has a reward at risk.
			if leftHas != rightHas {
				return leftHas
			}

			if leftHas && leftSlack != rightSlack {
				return leftSlack < rightSlack
			}
		}

		if !left.EndsAt.Equal(right.EndsAt) {
			return left.EndsAt.Before(right.EndsAt)
		}

		// Exact ties must not follow the map iteration order inventory came
		// from, or the same ranking would change between refreshes.
		return left.ID < right.ID
	})

	return earnable
}

// chooseCampaign picks the campaign the miner should work on.
func (e *Engine) chooseCampaign(campaigns []Campaign) (*Campaign, *Drop) {
	campaign, drop, _ := e.pickCampaign(campaigns)

	return campaign, drop
}

// pickCampaign picks the campaign the miner should work on and, when the pick
// is not the first of the ranking, names the reason it kept another. It keeps
// the campaign already being mined while it can still earn, because one minute
// of progress is not worth throwing away for a campaign that is only slightly
// closer to its deadline. A game higher in the priority list takes over, as
// does an earlier deadline, or under low_availability a campaign whose tightest
// drop has less slack by campaignSlackMargin, as long as a tracked channel can
// play the challenger now. A manual pick holds until it can no longer earn.
func (e *Engine) pickCampaign(campaigns []Campaign) (*Campaign, *Drop, string) {
	now := time.Now()
	ranked := e.rankedCampaigns(campaigns)

	top, topDrop, ok := firstEarnable(ranked, now)
	if !ok {
		return nil, nil, ""
	}

	e.mu.RLock()
	current := e.campaign
	manual := e.manualCampaign
	e.mu.RUnlock()

	if manual != "" {
		if picked, ok := campaignByID(ranked, manual); ok {
			if pickedDrop, ok := picked.EarnableDrop(now); ok {
				return &picked, &pickedDrop, manualHoldReason(ranked, picked.ID)
			}
		}
	}

	if current == nil {
		return top, topDrop, ""
	}

	held, ok := campaignByID(ranked, current.ID)
	if !ok {
		return top, topDrop, ""
	}

	heldDrop, ok := held.EarnableDrop(now)
	if !ok {
		return top, topDrop, ""
	}

	if top.ID == held.ID {
		return top, topDrop, ""
	}

	// A takeover must be watchable now. A campaign that is only tighter on
	// paper, on a game nobody streams, would cost the minutes already watched
	// on the held one and mine nothing. With no channel at all the pick is left
	// to the directory walk, which is what step does when the hold finds no
	// stream.
	if !e.watchable(*top) {
		return &held, &heldDrop, HoldNoChannel
	}

	settings := e.Settings()
	if priorityRank(settings.Priority, top.Game.Name) < priorityRank(settings.Priority, held.Game.Name) {
		return top, topDrop, ""
	}

	if settings.PriorityMode == PriorityLowAvailability {
		topSlack, topHas := top.tightestSlack(now)
		heldSlack, heldHas := held.tightestSlack(now)

		if topHas && heldHas && heldSlack-topSlack >= campaignSlackMargin {
			return top, topDrop, ""
		}

		return &held, &heldDrop, HoldSlack
	}

	if top.EndsAt.Before(held.EndsAt) {
		return top, topDrop, ""
	}

	return &held, &heldDrop, HoldDeadline
}

// manualHoldReason names a manual pick as the reason the mined campaign is not
// the ranking's first, and is empty when the pick already leads the ranking.
func manualHoldReason(ranked []Campaign, id string) string {
	if len(ranked) == 0 || ranked[0].ID == id {
		return ""
	}

	return HoldManual
}

// firstEarnable returns the first campaign with a drop that can be progressed.
func firstEarnable(campaigns []Campaign, now time.Time) (*Campaign, *Drop, bool) {
	for index := range campaigns {
		campaign := campaigns[index]
		if drop, ok := campaign.EarnableDrop(now); ok {
			return &campaign, &drop, true
		}
	}

	return nil, nil, false
}

// campaignByID returns the campaign with the given ID.
func campaignByID(campaigns []Campaign, id string) (Campaign, bool) {
	for _, campaign := range campaigns {
		if campaign.ID == id {
			return campaign, true
		}
	}

	return Campaign{}, false
}

// manualSelectionLocked returns the campaign a person picked while it can still
// be earned, and drops the pick once it cannot. e.mu is held.
func (e *Engine) manualSelectionLocked(ranked []Campaign, now time.Time) (Campaign, Drop, bool) {
	if e.manualCampaign == "" {
		return Campaign{}, Drop{}, false
	}

	held, ok := campaignByID(ranked, e.manualCampaign)
	if !ok {
		e.manualCampaign = ""

		return Campaign{}, Drop{}, false
	}

	drop, ok := held.EarnableDrop(now)
	if !ok {
		e.manualCampaign = ""

		return Campaign{}, Drop{}, false
	}

	return held, drop, true
}

// campaignPickOrder returns the campaigns in the order a channel pick should
// try them: a game higher in the priority list first, then the campaign
// already being mined, then the rest of the ranked list. A manual pick moves
// its campaign to the front whatever the priority list says.
func (e *Engine) campaignPickOrder() []Campaign {
	e.mu.RLock()
	ranked := append([]Campaign(nil), e.ranked...)
	current := e.campaign
	manual := e.manualCampaign
	e.mu.RUnlock()

	if current == nil || len(ranked) == 0 {
		return ranked
	}

	held, ok := campaignByID(ranked, current.ID)
	if !ok {
		return ranked
	}

	if manual != "" && manual == held.ID {
		order := make([]Campaign, 0, len(ranked))
		order = append(order, held)

		for _, campaign := range ranked {
			if campaign.ID != held.ID {
				order = append(order, campaign)
			}
		}

		return order
	}

	settings := e.Settings()
	heldRank := priorityRank(settings.Priority, held.Game.Name)
	order := make([]Campaign, 0, len(ranked))

	for _, campaign := range ranked {
		if priorityRank(settings.Priority, campaign.Game.Name) < heldRank {
			order = append(order, campaign)
		}
	}

	order = append(order, held)

	for _, campaign := range ranked {
		if campaign.ID != held.ID &&
			priorityRank(settings.Priority, campaign.Game.Name) == heldRank {
			order = append(order, campaign)
		}
	}

	for _, campaign := range ranked {
		if priorityRank(settings.Priority, campaign.Game.Name) > heldRank {
			order = append(order, campaign)
		}
	}

	return order
}

// bestTrackedChannel returns the best tracked channel for the campaign a
// channel pick reaches first, or nil when no tracked channel works. The pick
// follows campaignPickOrder, so viewers can choose a channel inside a campaign
// but never another campaign.
func (e *Engine) bestTrackedChannel() (*Channel, *Campaign, *Drop) {
	order := e.campaignPickOrder()

	e.mu.RLock()
	channels := make([]Channel, 0, len(e.channels))
	for _, channel := range e.channels {
		channels = append(channels, channel)
	}
	e.mu.RUnlock()

	now := time.Now()

	for _, campaign := range order {
		drop, ok := campaign.EarnableDrop(now)
		if !ok {
			continue
		}

		var best, fallback *Channel

		for index := range channels {
			channel := channels[index]
			if !channel.Online || !e.channelEarns(channel, campaign) {
				continue
			}

			if e.leftForSilence(channel.ID) {
				if fallback == nil || e.channelBetter(channel, *fallback) {
					copied := channel
					fallback = &copied
				}

				continue
			}

			if best == nil || e.channelBetter(channel, *best) {
				copied := channel
				best = &copied
			}
		}

		// A channel that may still count beats no channel at all.
		if best == nil {
			best = fallback
		}

		if best != nil {
			selected := campaign

			return best, &selected, &drop
		}
	}

	return nil, nil, nil
}

// pickAnyChannel tries the campaigns in channel-pick order and returns the
// first live channel. It keeps the miner working when the campaign being mined
// has no stream.
func (e *Engine) pickAnyChannel(ctx context.Context, client *Client) (*Channel, *Campaign, *Drop, error) {
	order := e.campaignPickOrder()
	scan := newScanCache()

	now := time.Now()
	var (
		lastErr error
		tried   int
	)

	for _, campaign := range order {
		if !campaign.CanEarn(now) {
			continue
		}

		drop, ok := campaign.EarnableDrop(now)
		if !ok {
			continue
		}

		tried++

		channel, err := e.pickChannel(ctx, client, campaign, scan)
		if err != nil {
			lastErr = err
			e.log.Call("channel scan: %s failed: %s", campaign.Game.Name, err.Error())

			continue
		}

		if channel == nil {
			continue
		}

		return channel, &campaign, &drop, nil
	}

	if lastErr != nil {
		e.log.Call("channel scan: %d campaign(s) tried, last error: %s", tried, lastErr.Error())
	} else {
		e.log.Call("channel scan: %d campaign(s) tried, no live stream", tried)
	}

	return nil, nil, nil, lastErr
}

// pickChannel finds a live channel that can progress the campaign. scan carries
// the answers the walk already paid for, so a directory or a channel is asked
// once while the engine tries one campaign after another.
func (e *Engine) pickChannel(ctx context.Context, client *Client, campaign Campaign, scan *scanCache) (*Channel, error) {
	if len(campaign.AllowChannels) > 0 {
		live, err := e.allowedLiveChannels(ctx, client, campaign)
		if err != nil {
			return nil, err
		}

		e.loadAvailable(ctx, client, live, scan)

		if channel := e.pickNotSilent(e.filterPaying(campaign, live, scan, e.campaignPickOrder())); channel != nil {
			return channel, nil
		}
	}

	if campaign.Game.Slug == "" {
		return nil, nil
	}

	channels, err := client.GameDirectory(ctx, campaign.Game.Slug, 20)
	if err != nil {
		return nil, err
	}

	if len(channels) == 0 {
		return nil, nil
	}

	sort.SliceStable(channels, func(i, j int) bool {
		return channels[i].Viewers > channels[j].Viewers
	})

	for index := range channels {
		channels[index].Game = campaign.Game
		channels[index].ACL = false
	}

	// An allow-list campaign is earned on its own channels and nowhere else.
	// The directory is the wider net that finds one the allow-list request did
	// not reach, so it is filtered to the list instead of trusted: watching a
	// channel the list does not name would earn nothing while the dashboard said
	// the campaign was being mined.
	if len(campaign.AllowChannels) > 0 {
		channels = allowedOnly(campaign, channels)

		if len(channels) == 0 {
			return nil, nil
		}
	}

	// The directory carried the drops filter already, so no per-channel answer
	// is needed to trust it.
	return e.pickNotSilent(e.filterPaying(campaign, channels, scan, e.campaignPickOrder())), nil
}

// allowedOnly keeps the channels a campaign's allow list names, and marks them
// as coming from that list.
func allowedOnly(campaign Campaign, channels []Channel) []Channel {
	kept := make([]Channel, 0, len(channels))

	for _, channel := range channels {
		for _, allowed := range campaign.AllowChannels {
			if allowed.ID != "" && allowed.ID == channel.ID {
				channel.ACL = true
				kept = append(kept, channel)

				break
			}
		}
	}

	return kept
}

// pickNotSilent returns the first channel that was not just left for silence,
// or the first one when every candidate was, because a channel that may still
// count beats no channel at all.
func (e *Engine) pickNotSilent(channels []Channel) *Channel {
	for index := range channels {
		if !e.leftForSilence(channels[index].ID) {
			return &channels[index]
		}
	}

	if len(channels) == 0 {
		return nil
	}

	return &channels[0]
}

// switchChannel records the channel to watch.
func (e *Engine) switchChannel(channel Channel, campaign Campaign, drop *Drop) {
	e.mu.Lock()
	if e.manualCampaign != "" && e.manualCampaign != campaign.ID {
		e.manualCampaign = ""
	}

	var left *Channel

	if e.channel != nil {
		copied := *e.channel
		left = &copied
	}

	// A new channel starts with a clean slate: a silent beat from the previous
	// one must not count against it. The same channel keeps its streak, because
	// a refresh picks it again every minute or so and a reset there would keep
	// the leave rule out of reach.
	if e.channel == nil || e.channel.ID != channel.ID {
		e.clearProgressMissesLocked()
	}
	changed := e.campaign == nil || e.campaign.ID != campaign.ID

	e.channel = &channel
	e.campaign = &campaign
	e.drop = drop

	// A campaign the channel pick moved to outranks the ranking only as a
	// manual pick; any other was reached because the first of the ranking had
	// no channel to watch. The same campaign keeps the reason its pick gave,
	// such as a slack margin that was too small to take over.
	if changed {
		switch {
		case e.manualCampaign == campaign.ID:
			e.holdReason = manualHoldReason(e.ranked, campaign.ID)
		case len(e.ranked) > 0 && e.ranked[0].ID != campaign.ID:
			e.holdReason = HoldNoChannel
		default:
			e.holdReason = ""
		}
	}
	e.mu.Unlock()

	// Name both ends and the campaign that moved the miner, so a report can
	// tell where the minutes were going.
	if left != nil && left.ID != channel.ID {
		e.log.Info("channel switch: leaving %s (%s) for %s (%s) to work on %s",
			left.DisplayName, left.Game.Name, channel.DisplayName, campaign.Game.Name, campaign.Name)
	}

	e.log.Info("watching %s (%s) for %s", channel.DisplayName, campaign.Game.Name, campaign.Name)
}

// watchable reports whether a tracked channel can progress the campaign now,
// because a campaign can take the miner over only when it can be watched.
func (e *Engine) watchable(campaign Campaign) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	for _, channel := range e.channels {
		if channel.Online && e.channelEarns(channel, campaign) {
			return true
		}
	}

	return false
}

// mine sends one watch heartbeat, reads the progress Twitch counted, and waits
// for the next beat. Twitch advances the watch time of the drop that is active
// on the channel, which it reports through the current drop query.
func (e *Engine) mine(ctx context.Context, client *Client) error {
	channel := e.watchingChannel()
	if channel == nil {
		return nil
	}

	e.setState(StateWatching, fmt.Sprintf("watching %s", channel.DisplayName))

	if err := e.sendBeat(ctx, client, *channel); err != nil {
		e.log.Warn("watch heartbeat failed for %s: %s", channel.DisplayName, err.Error())
		e.clearWatching()
		e.sleep(ctx, 10*time.Second)

		return nil
	}

	ok, err := e.syncProgress(ctx, client, *channel)
	if err != nil {
		e.log.Warn("progress query failed: %s", err.Error())
	}

	if !ok && e.noteOverrun() {
		e.sleep(ctx, 10*time.Second)

		return nil
	}

	if e.noteProgress(*channel, ok) {
		e.log.Info("%s no longer reports a drop; picking another channel and leaving it out for %d minute(s)",
			channel.DisplayName, int(silentLeaveCooldown.Minutes()))
		e.clearWatching()
		e.sleep(ctx, 10*time.Second)

		return nil
	}

	e.sleep(ctx, heartbeatInterval)

	return nil
}

// sendBeat sends one watch payload and records when. Both senders go through
// here, so a beat is counted once and logged once.
func (e *Engine) sendBeat(ctx context.Context, client *Client, channel Channel) error {
	if err := client.SendWatch(ctx, channel.Login); err != nil {
		return err
	}

	e.mu.Lock()
	e.lastHeartbeat = time.Now()
	e.mu.Unlock()

	e.log.Call("Sending watch payload to: %s", channel.DisplayName)

	return nil
}

// keepBeating sends the watch payload whenever the last one is older than the
// given age, which happens while the mining loop is fetching the inventory or
// waiting for a GraphQL call. Twitch counts a beat only while the payload keeps
// arriving, so a gap in the payload is a gap in the watch time. The mining loop
// keeps the decisions: this only sends.
func (e *Engine) keepBeating(ctx context.Context, stale time.Duration) {
	ticker := time.NewTicker(stale / 5)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			channel, due := e.beatDue(now, stale)
			if !due {
				continue
			}

			client := e.Client()
			if client == nil {
				continue
			}

			if err := e.sendBeat(ctx, client, *channel); err != nil && ctx.Err() == nil {
				e.log.Call("watch payload for %s failed while the miner was busy: %s", channel.DisplayName, err.Error())
			}
		}
	}
}

// beatDue reports whether the watched channel has gone without a payload for
// longer than stale, and records the send. A stopped miner and a channel that
// is no longer watched are never due.
func (e *Engine) beatDue(now time.Time, stale time.Duration) (*Channel, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.channel == nil || e.stopped || now.Sub(e.lastHeartbeat) < stale {
		return nil, false
	}

	e.lastHeartbeat = now

	channel := *e.channel

	return &channel, true
}

// syncProgress asks Twitch which drop is gaining minutes on the channel and
// applies the reported minutes to the local inventory.
func (e *Engine) syncProgress(ctx context.Context, client *Client, channel Channel) (bool, error) {
	dropID, minutes, ok, err := client.CurrentDrop(ctx, channel.ID)
	if err != nil || !ok {
		return false, err
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	for index := range e.campaigns {
		for dropIndex := range e.campaigns[index].Drops {
			drop := &e.campaigns[index].Drops[dropIndex]
			if drop.ID != dropID {
				continue
			}

			if drop.CurrentMinutes != minutes {
				drop.CurrentMinutes = minutes
				e.log.Call("Drop progress from GQL: %s (%s, %d/%d)", drop.Name,
					e.campaigns[index].Game.Name, minutes, drop.RequiredMinutes)
			}

			// Twitch confirmed the minutes, so the drop is not overrunning.
			if drop.CurrentMinutes < drop.RequiredMinutes {
				drop.OverrunMinutes = 0
			}

			if e.campaign != nil && e.campaign.ID == e.campaigns[index].ID {
				copied := *drop
				e.drop = &copied
			}

			return true, nil
		}
	}

	return false, nil
}

// noteOverrun counts a beat that produced no confirmed minutes for the active
// drop. Once the drop runs MaxExtraMinutes over its requirement the engine
// gives up on it until the next refresh.
func (e *Engine) noteOverrun() bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.drop == nil || e.campaign == nil {
		return false
	}

	for index := range e.campaigns {
		if e.campaigns[index].ID != e.campaign.ID {
			continue
		}

		for dropIndex := range e.campaigns[index].Drops {
			drop := &e.campaigns[index].Drops[dropIndex]
			if drop.ID != e.drop.ID {
				continue
			}

			drop.OverrunMinutes++

			if drop.OverrunMinutes >= MaxExtraMinutes {
				e.log.Warn("%s is %d minute(s) past its requirement; giving up until the next refresh",
					drop.Name, drop.OverrunMinutes)
				e.drop = nil
				e.channel = nil

				return true
			}
		}
	}

	return false
}

// Twitch skips the drop report for a beat or two, and only counts a full
// minute of watching. Two silent beats made the miner bounce between channels
// without giving the minute time to land, so a longer streak holds the channel
// before giving up on it.
const (
	// heartbeatInterval is how often the mining loop sends a watch payload, and
	// how often Twitch has to hear from the miner to keep counting the watch.
	heartbeatInterval = 20 * time.Second
	// heartbeatGap is the longest a watch payload may be missing before the
	// beat goroutine sends one. It sits a quarter above heartbeatInterval, so
	// on a normal beat the mining loop sends first and only one payload goes
	// out; in a refresh, which takes about a minute of GraphQL calls, the
	// goroutine fills the gap.
	heartbeatGap = heartbeatInterval + heartbeatInterval/4
	// progressWarnMisses is the silent-beat count that logs a warning, because
	// a streak this long usually means Twitch is not counting watch time.
	progressWarnMisses = 3
	// progressLeaveMisses is the silent-beat count that gives up on the
	// channel, about four minutes of heartbeats.
	progressLeaveMisses = 10
	// silentLeaveCooldown is how long a channel left for silence stays out of
	// the picks. It outlasts one refresh and one silent streak, so the miner
	// does not bounce between two channels that never count.
	silentLeaveCooldown = 10 * time.Minute
)

// clearProgressMissesLocked starts a clean silent-beat streak. e.mu is held.
func (e *Engine) clearProgressMissesLocked() {
	e.progressMisses = 0
}

// noteProgress records whether Twitch reported a drop for the watched channel.
// A silent streak means the channel no longer earns this campaign, so the
// caller should pick another one.
func (e *Engine) noteProgress(channel Channel, ok bool) bool {
	e.mu.Lock()
	if ok {
		e.progressMisses = 0
		e.mu.Unlock()

		return false
	}

	e.progressMisses++
	misses := e.progressMisses
	e.mu.Unlock()

	if misses == progressWarnMisses {
		e.log.Warn("Twitch has not reported a drop for %s over %d beats; it may not be counting watch time right now, holding the channel", channel.DisplayName, misses)
	}

	if misses < progressLeaveMisses {
		return false
	}

	e.mu.Lock()
	e.progressMisses = 0
	e.mu.Unlock()

	// The streak is over, so the channel stays out of the picks for a while
	// instead of being chosen again on the next beat.
	e.noteSilentLeave(channel.ID)

	return true
}

// noteSilentLeave records that a channel stopped reporting drops, so a pick
// prefers another one until the cooldown ends.
func (e *Engine) noteSilentLeave(id string) {
	if id == "" {
		return
	}

	now := time.Now()

	e.mu.Lock()
	for channelID, until := range e.silentUntil {
		if now.After(until) {
			delete(e.silentUntil, channelID)
		}
	}

	e.silentUntil[id] = now.Add(silentLeaveCooldown)
	e.mu.Unlock()
}

// leftForSilence reports whether the channel is still in its cooldown.
func (e *Engine) leftForSilence(id string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	until, ok := e.silentUntil[id]

	return ok && time.Now().Before(until)
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}

	return false
}
