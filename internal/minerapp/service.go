package minerapp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/migrations"
	"app/miner"
	"app/models"
)

// Keys of the persisted settings rows.
const (
	keyPriorityMode = "priority_mode"
	keyPriorityOnly = "priority_only"
	keyPriority     = "priority"
	keyExclude      = "exclude"
	keyQuality      = "connection_quality"
	keyRefresh      = "refresh_interval"
	keyDeviceID     = "device_id"
	keyProxy        = "proxy"
	keyLanguage     = "language"
	keyStopped      = "stopped"
	keyBadgesEmotes = "enable_badges_emotes"
	keyDropsCheck   = "available_drops_check"
)

// globalAccountID is the settings bucket for account-independent rows. No
// account row occupies the ID 0.
const globalAccountID = int64(0)

// sharedSettingKeys lists the settings that describe this machine and its
// network. Every account reads the same value.
var sharedSettingKeys = map[string]bool{
	keyLanguage: true,
	keyProxy:    true,
	keyQuality:  true,
	keyRefresh:  true,
}

// Service owns one miner engine per account and their persistence. One Service
// runs for the lifetime of the process; every method is safe for concurrent use.
type Service struct {
	mu sync.Mutex

	// baseDir is the application root.
	baseDir string
	// envProxy is the proxy from the environment, used until a setting is
	// stored. It keeps first runs simple on a server.
	envProxy string

	runtimes map[int64]*runtime

	// deviceIDs holds each account's stored X-Device-Id, so Twitch sees the same
	// device for an account after a restart and two accounts look like two
	// devices. deviceMu keeps it out of s.mu: an engine build asks for a device
	// ID while it runs.
	deviceIDs map[int64]string
	deviceMu  sync.Mutex

	// settingsMu keeps a settings read, change and write in one piece, so two
	// partial saves at once cannot overwrite each other's field and a read
	// beside a save sees one whole settings value. It stays out of s.mu:
	// reloadEveryEngine takes that one while this is held.
	settingsMu sync.RWMutex

	// tokenMu keeps a stored Twitch token and the engine client built from it
	// in one piece, so a sign-in, reload, logout and delete cannot interleave.
	tokenMu sync.Mutex

	// runMu keeps an account's stored stop flag, engine flag and mining loop
	// in one piece, so a start and a stop that overlap leave one of the two
	// states and never a mix.
	runMu sync.Mutex

	// accountsMu keeps the account list's default flag decided once, so a
	// create and a delete that overlap cannot leave two defaults or none.
	accountsMu sync.Mutex

	// loginClient builds a client for a token; tests replace it.
	loginClient func(token, deviceID string) *miner.Client

	// events is the system log stream (account 0).
	events *miner.LogBuffer

	// logLevel is the lowest level the process log keeps, for this stream and
	// every account's, so a log file holds one shape of line.
	logLevel miner.LogLevel

	// recordClaims writes new claims; tests replace it.
	recordClaims func(ctx context.Context, accountID int64, claims []models.Claim) error
}

// New builds the service from the environment. It does not start any engine:
// call Start from a tick or a handler.
func New(env *config.Env, app any) *Service {
	base := config.Root()
	events, level := newSystemLog(env)

	return &Service{
		baseDir:   base,
		envProxy:  env.String("TDMGO_PROXY", ""),
		runtimes:  map[int64]*runtime{},
		deviceIDs: map[int64]string{},
		events:    events,
		logLevel:  level,
	}
}

// SystemLog returns the system log stream (account 0).
func (s *Service) SystemLog() *miner.LogBuffer {
	return s.events
}

// Log returns the account's log buffer. The buffer exists before the engine
// does, so the log page works before the first start.
func (s *Service) Log(accountID int64) *miner.LogBuffer {
	if accountID == globalAccountID {
		return s.events
	}

	return s.runtimeShell(accountID).log
}

// Engine returns the account's engine, starting the engine structure when it
// does not exist yet.
func (s *Service) Engine(ctx context.Context, accountID int64) *miner.Engine {
	return s.runtimeFor(ctx, accountID).engine
}

// Start starts every account's engine whose mining is not stopped. A stopped
// account stays stopped across a restart, because that is what stopping means
// to the person who pressed it.
func (s *Service) Start(ctx context.Context) {
	s.chmodDatabase(ctx)

	accounts, err := model.Query[models.Account]().OrderBy("id").Get(ctx)
	if err != nil {
		s.events.Error("miner boot failed: %s", err.Error())

		return
	}

	started, stopped := 0, 0

	for _, account := range accounts {
		if s.loadSettings(ctx, account.ID).Stopped {
			engine := s.Engine(ctx, account.ID)
			engine.Stop()
			stopped++

			continue
		}

		s.StartAccount(ctx, account.ID)
		started++
	}

	s.events.Info("miner started for %d account(s), %d stopped", started, stopped)
}

// StartAccount loads the account's settings and token, then mines until
// StopAccount or the process ends. It is safe to call more than once.
func (s *Service) StartAccount(ctx context.Context, accountID int64) {
	s.runMu.Lock()
	defer s.runMu.Unlock()

	s.setStopped(ctx, accountID, false)

	rt := s.runtimeFor(ctx, accountID)
	rt.engine.Start()
	rt.start(ctx, rt.engine)
}

// StopOnSignal ends every account's mining loop when the channel receives a
// signal, and says so in the log. The mining loops outlive the server's own
// shutdown, so without this the process ends mid-beat and Twitch waits for a
// connection that never closes. The loop is stopped, never flagged: a restart
// mines again unless someone pressed Stop.
func (s *Service) StopOnSignal(signals <-chan os.Signal) {
	<-signals

	s.events.Info("the miner stopped: the process is shutting down")
	s.Stop()
}

// Stop ends every account's mining loop.
func (s *Service) Stop() {
	s.runMu.Lock()
	defer s.runMu.Unlock()

	s.mu.Lock()
	runtimes := make([]*runtime, 0, len(s.runtimes))
	for _, rt := range s.runtimes {
		runtimes = append(runtimes, rt)
	}
	s.mu.Unlock()

	for _, rt := range runtimes {
		rt.stop()
	}
}

// StopAccount ends the account's mining loop and stores the choice, so the
// next start leaves it stopped until someone asks for mining again.
func (s *Service) StopAccount(ctx context.Context, accountID int64) {
	s.runMu.Lock()
	defer s.runMu.Unlock()

	s.setStopped(ctx, accountID, true)
	s.Engine(ctx, accountID).Stop()

	if rt := s.runtimeByID(accountID); rt != nil {
		rt.stop()
	}
}

// setStopped stores whether the account's mining is stopped. The row is
// upserted, so the flag is one fact whether or not the account ever saved a
// setting.
func (s *Service) setStopped(ctx context.Context, accountID int64, stopped bool) {
	value := "false"
	if stopped {
		value = "true"
	}

	now := date.Now(ctx).UTC()
	if _, err := db.Exec(ctx, `insert into settings (account_id, key, value, created_at, updated_at)
		values (?, ?, ?, ?, ?)
		on conflict (account_id, key) do update set value = excluded.value, updated_at = excluded.updated_at`,
		accountID, keyStopped, value, now, now); err != nil {
		s.Log(accountID).Warn("could not store the stopped flag: %s", err.Error())
	}
}

// Running reports whether the account's mining loop runs.
func (s *Service) Running(accountID int64) bool {
	rt := s.runtimeByID(accountID)

	return rt != nil && rt.runningNow()
}

// Snapshot returns the account's engine state, starting the engine structure
// when needed.
func (s *Service) Snapshot(ctx context.Context, accountID int64) miner.Snapshot {
	return s.Engine(ctx, accountID).Snapshot()
}

// StatusSnapshot returns the account's engine state without the inventory, for
// the call the dashboard makes every five seconds.
func (s *Service) StatusSnapshot(ctx context.Context, accountID int64) miner.Snapshot {
	return s.Engine(ctx, accountID).StatusSnapshot()
}

// GameSlugs returns the slug of every game the account's inventory knows, by
// lowercased name, so a stored claim that names only the game can still link
// to its Twitch page.
func (s *Service) GameSlugs(ctx context.Context, accountID int64) map[string]string {
	return s.Engine(ctx, accountID).GameSlugs()
}

// Channels returns the channels the account's engine tracks for live events.
func (s *Service) Channels(ctx context.Context, accountID int64) []miner.Channel {
	return s.Engine(ctx, accountID).Channels()
}

// RewardImages returns the images of the account's claimed rewards, by reward
// name, as the last refresh read them.
func (s *Service) RewardImages(ctx context.Context, accountID int64) map[string]string {
	return s.Engine(ctx, accountID).RewardImages()
}

// WatchChannel switches the account to a tracked channel by ID or login.
func (s *Service) WatchChannel(ctx context.Context, accountID int64, id string) error {
	return s.Engine(ctx, accountID).WatchChannel(id)
}

// Reload validates the account's stored token again and installs a client
// built from it, then restarts the inventory refresh.
func (s *Service) Reload(ctx context.Context, accountID int64) error {
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()

	rt := s.runtimeFor(ctx, accountID)

	engine := rt.engine

	token, ok, err := s.StoredToken(ctx, accountID)
	if err != nil {
		s.logTo(accountID, miner.LevelWarn, "reload failed: %s", err.Error())
		engine.SetLoggedOut(fmt.Sprintf("token: %s", err.Error()))

		return err
	}

	if !ok {
		s.logTo(accountID, miner.LevelWarn, "reload failed: %s", ErrNoSignIn.Error())
		engine.SetLoggedOut(ErrNoSignIn.Error())

		return ErrNoSignIn
	}

	settings := s.loadSettings(ctx, accountID)
	deviceID, _ := s.DeviceID(ctx, accountID)
	client := s.newLoginClient(token, deviceID, settings)
	if _, err := client.Validate(ctx); err != nil {
		s.logTo(accountID, miner.LevelWarn, "reload failed: %s", err.Error())
		engine.SetLoggedOut(fmt.Sprintf("login failed: %s", err.Error()))

		return err
	}

	engine.SetClient(client)
	s.logTo(accountID, miner.LevelInfo, "reloaded from the stored token")

	return nil
}

// Login checks a pasted token with Twitch, stores it, and makes it the
// account's active client.
func (s *Service) Login(ctx context.Context, accountID int64, text string) (miner.Identity, error) {
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()

	rt := s.runtimeFor(ctx, accountID)

	token, err := miner.ParseToken(text)
	if err != nil {
		s.logTo(accountID, miner.LevelWarn, "paste refused: %s", err.Error())

		return miner.Identity{}, err
	}

	settings := s.loadSettings(ctx, accountID)
	deviceID, _ := s.DeviceID(ctx, accountID)
	client := s.newLoginClient(token, deviceID, settings)

	// Validate before storing: a paste that Twitch rejects must not replace
	// the token that still works.
	identity, err := client.Validate(ctx)
	if err != nil {
		s.logTo(accountID, miner.LevelWarn, "paste rejected by Twitch: %s", err.Error())

		return miner.Identity{}, err
	}

	if err := s.storeToken(ctx, accountID, token); err != nil {
		s.logTo(accountID, miner.LevelError, "could not store the token: %s", err.Error())

		return miner.Identity{}, err
	}

	rt.engine.SetClient(client)
	s.logTo(accountID, miner.LevelInfo, "signed in as %s", identity.Login)

	return identity, nil
}

// DeviceID returns the account's persisted device ID, creating it on first use.
// Twitch sees the same X-Device-Id for that account after a restart, like the
// desktop miner does, and each account has an ID of its own, so the accounts of
// one install are not one device to Twitch.
func (s *Service) DeviceID(ctx context.Context, accountID int64) (string, error) {
	s.deviceMu.Lock()
	defer s.deviceMu.Unlock()

	if id := s.deviceIDs[accountID]; id != "" {
		return id, nil
	}

	rows, err := model.Query[models.Setting]().Where("account_id", "=", accountID).Where("key", "=", keyDeviceID).Get(ctx)
	if err == nil {
		for _, row := range rows {
			if id := decodeString(row.Value, ""); id != "" {
				s.deviceIDs[accountID] = id

				return id, nil
			}
		}
	}

	id := miner.NewDeviceID()
	if err := s.saveSetting(ctx, accountID, keyDeviceID, jsonString(id)); err != nil {
		return id, err
	}

	s.deviceIDs[accountID] = id

	return id, nil
}

// Language reads the interface language.
func (s *Service) Language(ctx context.Context) string {
	rows, err := model.Query[models.Setting]().
		Where("account_id", "=", globalAccountID).
		Where("key", "=", keyLanguage).Get(ctx)
	if err != nil {
		return miner.DefaultSettings().Language
	}

	for _, row := range rows {
		return decodeString(row.Value, miner.DefaultSettings().Language)
	}

	return miner.DefaultSettings().Language
}

// sameDay reports whether two instants fall on the same calendar day in loc.
// Claims are stored in UTC, while "today" is the day the person sees.
func sameDay(a, b time.Time, loc *time.Location) bool {
	first, second := a.In(loc), b.In(loc)

	return first.Year() == second.Year() && first.YearDay() == second.YearDay()
}

// Settings returns the account's stored settings.
func (s *Service) Settings(ctx context.Context, accountID int64) (miner.Settings, error) {
	return s.loadSettings(ctx, accountID), nil
}

// UpdateSettings stores the account's settings as they are.
func (s *Service) UpdateSettings(ctx context.Context, accountID int64, settings miner.Settings) error {
	_, err := s.PatchSettings(ctx, accountID, func(current *miner.Settings) {
		*current = settings
	})

	return err
}

// PatchSettings changes the account's settings and stores the result, and
// reports what it stored.
//
// The read, the change and the write run under one lock. A caller that read the
// settings itself, changed the field it owns and wrote them all back would
// revert every field another caller changed in between, and that is a real
// sequence: the interface saves the language from any page, so a settings page
// saving a slider at the same moment lost the language, and two open tabs lost
// whichever field was written first.
func (s *Service) PatchSettings(ctx context.Context, accountID int64, change func(*miner.Settings)) (miner.Settings, error) {
	s.settingsMu.Lock()

	settings := s.loadSettingsUnlocked(ctx, accountID)
	change(&settings)
	settings = settings.Normalize()
	shared, err := s.writeSettings(ctx, accountID, settings)
	s.settingsMu.Unlock()

	if err != nil {
		return miner.Settings{}, err
	}

	if shared {
		s.reloadEveryEngine(ctx)
	} else {
		s.Engine(ctx, accountID).UpdateSettings(settings)
	}

	s.logTo(accountID, miner.LevelInfo, "settings updated")

	return settings, nil
}

// writeSettings stores every settings row. A shared setting goes to the global
// bucket and reaches every account.
func (s *Service) writeSettings(ctx context.Context, accountID int64, settings miner.Settings) (bool, error) {
	values := map[string]any{
		keyPriorityMode: settings.PriorityMode,
		keyPriorityOnly: settings.PriorityOnly,
		keyPriority:     settings.Priority,
		keyExclude:      settings.Exclude,
		keyQuality:      settings.ConnectionQuality,
		keyRefresh:      settings.RefreshInterval,
		keyBadgesEmotes: settings.EnableBadgesEmotes,
		keyDropsCheck:   settings.AvailableDropsCheck,
		keyProxy:        settings.Proxy,
		keyLanguage:     settings.Language,
	}

	shared := false
	for key, value := range values {
		encoded, err := json.Marshal(value)
		if err != nil {
			return false, fmt.Errorf("encode %s: %w", key, err)
		}

		bucket := accountID
		if sharedSettingKeys[key] {
			bucket, shared = globalAccountID, true
		}

		if err := s.saveSetting(ctx, bucket, key, string(encoded)); err != nil {
			return false, err
		}
	}

	if shared {
		// A shared fact keeps one home. A row left in the account bucket by an
		// older version would be a second copy that no longer changes.
		query := "delete from settings where account_id = ? and key in (" + placeholders(len(sharedSettingKeys)) + ")"
		args := make([]any, 0, len(sharedSettingKeys)+1)
		args = append(args, accountID)

		for key := range sharedSettingKeys {
			args = append(args, key)
		}

		if _, err := db.Exec(ctx, query, args...); err != nil {
			return false, err
		}
	}

	return shared, nil
}

// reloadEveryEngine pushes stored settings to every running engine, so a
// shared change reaches the accounts that did not make it.
func (s *Service) reloadEveryEngine(ctx context.Context) {
	s.mu.Lock()
	ids := make([]int64, 0, len(s.runtimes))
	for id := range s.runtimes {
		ids = append(ids, id)
	}
	s.mu.Unlock()

	for _, id := range ids {
		s.Engine(ctx, id).UpdateSettings(s.loadSettings(ctx, id))
	}
}

// loadSettings reads the account's settings rows, falling back to the defaults.
func (s *Service) loadSettings(ctx context.Context, accountID int64) miner.Settings {
	s.settingsMu.RLock()
	defer s.settingsMu.RUnlock()

	return s.loadSettingsUnlocked(ctx, accountID)
}

// loadSettingsUnlocked reads the account's settings rows while the caller
// holds settingsMu.
func (s *Service) loadSettingsUnlocked(ctx context.Context, accountID int64) miner.Settings {
	settings := miner.DefaultSettings()

	// A proxy the settings table holds wins over the environment, so an empty
	// stored value really means "no proxy".
	proxyStored := false

	apply := func(row models.Setting) {
		switch row.Key {
		case keyPriorityMode:
			settings.PriorityMode = decodeString(row.Value, settings.PriorityMode)
		case keyPriorityOnly:
			settings.PriorityOnly = decodeBool(row.Value, settings.PriorityOnly)
		case keyPriority:
			settings.Priority = decodeList(row.Value, settings.Priority)
		case keyExclude:
			settings.Exclude = decodeList(row.Value, settings.Exclude)
		case keyQuality:
			settings.ConnectionQuality = decodeInt(row.Value, settings.ConnectionQuality)
		case keyRefresh:
			settings.RefreshInterval = decodeInt(row.Value, settings.RefreshInterval)
		case keyBadgesEmotes:
			settings.EnableBadgesEmotes = decodeBool(row.Value, settings.EnableBadgesEmotes)
		case keyDropsCheck:
			settings.AvailableDropsCheck = decodeBool(row.Value, settings.AvailableDropsCheck)
		case keyStopped:
			settings.Stopped = decodeBool(row.Value, settings.Stopped)
		case keyProxy:
			settings.Proxy = decodeString(row.Value, settings.Proxy)
			proxyStored = true
		}
	}

	rows, err := model.Query[models.Setting]().Where("account_id", "=", accountID).Get(ctx)
	if err == nil {
		for _, row := range rows {
			apply(row)
		}
	}

	// The shared bucket wins. An account row for a shared key is what this
	// replaced, so an existing install keeps its value until the next save.
	if accountID != globalAccountID {
		sharedRows, err := model.Query[models.Setting]().Where("account_id", "=", globalAccountID).Get(ctx)
		if err == nil {
			for _, row := range sharedRows {
				if sharedSettingKeys[row.Key] {
					apply(row)
				}
			}
		}
	}

	settings.Language = s.Language(ctx)

	// Until a proxy is stored, the environment value fills in.
	if !proxyStored {
		settings.Proxy = s.envProxy
	}

	return settings.Normalize()
}

// placeholders returns n comma-separated question marks, so the IN list grows
// with the values instead of with the text of the query.
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// saveSetting writes one settings row into a bucket.
func (s *Service) saveSetting(ctx context.Context, accountID int64, key, value string) error {
	now := date.Now(ctx).UTC()
	_, err := db.Table("settings").Upsert(ctx,
		[]db.Values{{"account_id": accountID, "key": key, "value": value, "created_at": now, "updated_at": now}},
		[]string{"account_id", "key"}, []string{"value", "updated_at"},
	)

	return err
}

// Claims returns the account's newest claims, newest first.
func (s *Service) Claims(ctx context.Context, accountID int64, limit int) ([]models.Claim, error) {
	if limit <= 0 {
		limit = 50
	}

	return model.Query[models.Claim]().Where("account_id", "=", accountID).OrderByDesc("claimed_at").Limit(limit).Get(ctx)
}

// ClaimCounts returns the account's total and today's claim counts.
func (s *Service) ClaimCounts(ctx context.Context, accountID int64) (total, today int, err error) {
	totalRows, err := model.Query[models.Claim]().Where("account_id", "=", accountID).Get(ctx)
	if err != nil {
		return 0, 0, err
	}

	total = len(totalRows)
	now := date.Now(ctx)

	for _, claim := range totalRows {
		if sameDay(claim.ClaimedAt, now, time.Local) {
			today++
		}
	}

	return total, today, nil
}

// storeClaim records a drop the account's engine just claimed. It runs on the
// engine goroutine, so the write is bounded by its own timeout.
func (s *Service) storeClaim(accountID int64, event miner.ClaimEvent) {
	rt := s.runtimeByID(accountID)
	var scope context.Context
	if rt != nil {
		scope = rt.storeScope()
	}

	// Without the application scope the database cannot be reached; skipping
	// the record beats crashing the miner.
	if scope == nil {
		if rt != nil {
			rt.log.Warn("claim for %s not stored: the miner is not running", event.DropName)
		}

		return
	}

	ctx, cancel := context.WithTimeout(scope, 5*time.Second)
	defer cancel()

	claimedAt := event.ClaimedAt
	if claimedAt.IsZero() {
		// The engine goroutine can hand this write a context without the
		// application clock, and an engine event that carries no time still
		// needs a stamp. The process clock is the only answer left.
		claimedAt = time.Now().UTC()
	}

	claim := models.Claim{
		AccountID:  accountID,
		DropID:     event.DropID,
		DropName:   event.DropName,
		CampaignID: event.CampaignID,
		Game:       event.Game,
		Rewards:    event.Rewards,
		ClaimedAt:  claimedAt,
	}

	if err := s.record(ctx, accountID, []models.Claim{claim}); err != nil {
		if rt := s.runtimeByID(accountID); rt != nil {
			rt.log.Warn("could not store claim: %s", err.Error())
		}
	}
}

// record stores claims through model.Create, or through the test hook.
func (s *Service) record(ctx context.Context, accountID int64, claims []models.Claim) error {
	if s.recordClaims != nil {
		return s.recordClaims(ctx, accountID, claims)
	}

	for index := range claims {
		claim := claims[index]
		claim.AccountID = accountID
		if err := model.Create(ctx, &claim); err != nil {
			if db.IsUniqueViolation(err) {
				continue
			}

			return err
		}
	}

	return nil
}

// StoreClaims writes claims an account's engine reported, so a restart keeps
// history.
func (s *Service) StoreClaims(ctx context.Context, accountID int64, claims []models.Claim) error {
	return s.record(ctx, accountID, claims)
}

// chmodDatabase tightens the database file again on start, because a restored
// backup can come back wider. Errors are ignored because the migration already
// reports them.
func (s *Service) chmodDatabase(ctx context.Context) {
	cfg := config.From(ctx)

	_ = migrations.ChmodDatabaseFile(cfg.Database.URL, cfg.App.BasePath)
}

// SetRecordHook replaces the claim writer, for tests.
func (s *Service) SetRecordHook(hook func(ctx context.Context, accountID int64, claims []models.Claim) error) {
	s.recordClaims = hook
}

// SetLoginClientFactory replaces the client the login flow builds, for tests.
func (s *Service) SetLoginClientFactory(factory func(token, deviceID string) *miner.Client) {
	s.loginClient = factory
}

// jsonString encodes a plain string the way the settings rows store values.
func jsonString(value string) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return `""`
	}

	return string(encoded)
}

// decodeBool reads a boolean value, falling back to fallback.
func decodeBool(raw string, fallback bool) bool {
	value, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}

	return value
}

func decodeString(raw, fallback string) string {
	var value string
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return fallback
	}

	return value
}

func decodeList(raw string, fallback []string) []string {
	var value []string
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return fallback
	}

	return value
}

func decodeInt(raw string, fallback int) int {
	var value int
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return fallback
	}

	return value
}
