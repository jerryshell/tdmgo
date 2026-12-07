// Package api serves the miner's JSON API for the web interface. Reads and
// miner actions take an ?account=ID parameter and default to the default
// account; the account itself is managed under /api/accounts.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/internal/access"
	"app/internal/minerapp"
	"app/miner"
	"app/models"
	"app/services"
)

// AccountView names the account a response describes.
type AccountView struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Status describes the miner for the dashboard.
type StatusResponse struct {
	Account       AccountView     `json:"account"`
	State         string          `json:"state"`
	Detail        string          `json:"detail"`
	Login         string          `json:"login"`
	UserID        string          `json:"user_id"`
	Channel       *miner.Channel  `json:"channel"`
	Campaign      *miner.Campaign `json:"campaign"`
	Drop          *miner.Drop     `json:"drop"`
	Stopped       bool            `json:"stopped"`
	Running       bool            `json:"running"`
	CookieJar     bool            `json:"cookie_jar"`
	ClaimedTotal  int             `json:"claimed_total"`
	ClaimedToday  int             `json:"claimed_today"`
	LastHeartbeat time.Time       `json:"last_heartbeat"`
	LastRefresh   time.Time       `json:"last_refresh"`
	LastError     string          `json:"last_error"`
	Settings      miner.Settings  `json:"settings"`
	Channels      []ChannelView   `json:"channels"`
}

// ShowStatus returns the current miner state.
func ShowStatus(r *web.Request) *web.Response {
	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	return web.JSON(statusFor(r, id))
}

// CurrentJar reports the stored cookie jar of the account the request scopes,
// never its contents.
func CurrentJar(r *web.Request) minerapp.JarInfo {
	service := services.From(r).Miner

	id, err := resolveAccount(r)
	if err != nil {
		id, _ = service.DefaultAccountID(r)
	}

	return service.JarInfo(r, id)
}

// CurrentStatus collects the miner state for Inertia pages. A stale account
// parameter falls back to the default account.
func CurrentStatus(r *web.Request) StatusResponse {
	service := services.From(r).Miner

	accountID, err := resolveAccount(r)
	if err != nil {
		accountID, _ = service.DefaultAccountID(r)
	}

	return statusFor(r, accountID)
}

// statusFor collects the miner state of one account.
func statusFor(r *web.Request, accountID int64) StatusResponse {
	service := services.From(r).Miner

	snapshot := service.Snapshot(r, accountID)
	total, today, _ := service.ClaimCounts(r, accountID)

	return StatusResponse{
		Account:       currentAccount(r, accountID),
		State:         snapshot.State,
		Detail:        snapshot.Detail,
		Login:         snapshot.Login,
		UserID:        snapshot.UserID,
		Channel:       snapshot.Channel,
		Campaign:      snapshot.Campaign,
		Drop:          snapshot.Drop,
		Stopped:       snapshot.Stopped,
		Running:       service.Running(accountID),
		CookieJar:     service.JarInfo(r, accountID).Exists,
		ClaimedTotal:  total,
		ClaimedToday:  today,
		LastHeartbeat: snapshot.LastHeartbeat,
		LastRefresh:   snapshot.LastRefresh,
		LastError:     snapshot.LastError,
		Settings:      visibleSettings(r, snapshot.Settings),
		Channels:      channelViews(service.Channels(r, accountID), snapshot.Channel),
	}
}

// resolveAccount maps the ?account= parameter to an account ID, defaulting to
// the default account. An empty parameter or a missing account is an error for
// JSON endpoints.
func resolveAccount(r *web.Request) (int64, error) {
	service := services.From(r).Miner

	requested := strings.TrimSpace(r.URL.Query().Get("account"))
	if requested == "" {
		return service.DefaultAccountID(r)
	}

	id, err := strconv.ParseInt(requested, 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("unknown account %q", requested)
	}

	exists, err := service.AccountExists(r, id)
	if err != nil {
		return 0, err
	}

	if !exists {
		return 0, fmt.Errorf("unknown account %d", id)
	}

	return id, nil
}

// accountOr404 resolves the account from the query string; ok is false when a
// not-found response is already prepared.
func accountOr404(r *web.Request) (int64, *web.Response, bool) {
	id, err := resolveAccount(r)
	if err != nil {
		return 0, web.Abortf(http.StatusNotFound, "%s", err.Error()), false
	}

	return id, nil, true
}

// currentAccount names the account a response describes.
func currentAccount(r *web.Request, accountID int64) AccountView {
	name := ""
	if account, err := model.Find[models.Account](r, accountID); err == nil {
		name = account.Name
	}

	return AccountView{ID: accountID, Name: name}
}

// Accounts lists every account with its live state.
func Accounts(r *web.Request) *web.Response {
	return web.JSON(map[string]any{"accounts": services.From(r).Miner.Overview(r)})
}

// StoreAccount adds an account.
func StoreAccount(r *web.Request) *web.Response {
	form, err := r.Validate[accountInput]()
	if err != nil {
		return web.Fail(err)
	}

	account, err := services.From(r).Miner.CreateAccount(r, form.Name)
	if err != nil {
		return accountError(err)
	}

	return web.Created(account)
}

// accountError maps a request the caller can fix to a 422 and keeps every
// other failure a 500.
func accountError(err error) *web.Response {
	if errors.Is(err, minerapp.ErrAccountNameTaken) {
		return web.Abortf(http.StatusUnprocessableEntity, "%s", err.Error())
	}

	return web.Fail(err)
}

// UpdateAccount renames an account.
func UpdateAccount(r *web.Request) *web.Response {
	account, err := model.FromRoute[models.Account](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	form, err := r.Validate[accountInput]()
	if err != nil {
		return web.Fail(err)
	}

	if err := services.From(r).Miner.RenameAccount(r, account.ID, form.Name); err != nil {
		return accountError(err)
	}

	renamed, err := model.Find[models.Account](r, account.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(renamed)
}

// DeleteAccount stops the account and removes its jar, settings, and claims.
func DeleteAccount(r *web.Request) *web.Response {
	account, err := model.FromRoute[models.Account](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	if err := services.From(r).Miner.DeleteAccount(r, account.ID); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"ok": true})
}

// ChannelView is a tracked channel with its current watch state.
type ChannelView struct {
	miner.Channel
	Watching bool `json:"watching"`
}

// Channels lists the channels the miner tracks for live drop and stream events.
func Channels(r *web.Request) *web.Response {
	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	return web.JSON(map[string]any{"channels": channelsFor(r, id)})
}

// CurrentChannels builds the channel list for Inertia pages.
func CurrentChannels(r *web.Request) []ChannelView {
	id, err := resolveAccount(r)
	if err != nil {
		id, _ = services.From(r).Miner.DefaultAccountID(r)
	}

	return channelsFor(r, id)
}

// channelsFor builds the channel list of one account.
func channelsFor(r *web.Request, accountID int64) []ChannelView {
	service := services.From(r).Miner
	snapshot := service.Snapshot(r, accountID)

	return channelViews(service.Channels(r, accountID), snapshot.Channel)
}

// channelViews marks the channel the engine is watching.
func channelViews(channels []miner.Channel, watching *miner.Channel) []ChannelView {
	views := make([]ChannelView, 0, len(channels))
	for _, channel := range channels {
		views = append(views, ChannelView{
			Channel:  channel,
			Watching: watching != nil && watching.ID == channel.ID,
		})
	}

	return views
}

// WatchChannel switches to a tracked channel by ID or login.
func WatchChannel(r *web.Request) *web.Response {
	form, err := r.Validate[watchChannelInput]()
	if err != nil {
		return web.Fail(err)
	}

	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	if err := services.From(r).Miner.WatchChannel(r, id, form.ID); err != nil {
		return web.JSON(map[string]any{"ok": false, "error": err.Error()})
	}

	return web.JSON(map[string]any{"ok": true})
}

// CampaignView is one campaign in the inventory list.
type CampaignView struct {
	miner.Campaign
	ClaimedDrops     int         `json:"claimed_drops"`
	TotalDrops       int         `json:"total_drops"`
	RemainingMinutes int         `json:"remaining_minutes"`
	Progress         float64     `json:"progress"`
	Active           bool        `json:"active"`
	Upcoming         bool        `json:"upcoming"`
	Excluded         bool        `json:"excluded"`
	ActiveDrop       *miner.Drop `json:"active_drop"`
}

// Campaigns lists every known campaign with its progress.
func Campaigns(r *web.Request) *web.Response {
	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	return web.JSON(map[string]any{"campaigns": campaignsFor(r, id), "updated_at": time.Now()})
}

// CurrentCampaigns builds the campaign views for Inertia pages.
func CurrentCampaigns(r *web.Request) []CampaignView {
	id, err := resolveAccount(r)
	if err != nil {
		id, _ = services.From(r).Miner.DefaultAccountID(r)
	}

	return campaignsFor(r, id)
}

// campaignsFor builds the campaign views of one account.
func campaignsFor(r *web.Request, accountID int64) []CampaignView {
	snapshot := services.From(r).Miner.Snapshot(r, accountID)
	settings := CurrentSettings(r)
	now := time.Now()

	views := make([]CampaignView, 0, len(snapshot.Campaigns))
	for _, campaign := range snapshot.Campaigns {
		view := CampaignView{
			Campaign:         campaign,
			ClaimedDrops:     campaign.ClaimedDrops(),
			TotalDrops:       len(campaign.Drops),
			RemainingMinutes: campaign.RemainingMinutes(),
			Progress:         campaign.Progress(),
			Active:           campaign.Active(now),
			Upcoming:         campaign.Upcoming(now),
			Excluded:         contains(settings.Exclude, campaign.Game.Name),
		}

		if drop, ok := campaign.EarnableDrop(now); ok {
			view.ActiveDrop = &drop
		}

		views = append(views, view)
	}

	return views
}

// GameView is a game with its priority and exclusion flags.
type GameView struct {
	miner.Game
	Priority bool `json:"priority"`
	Excluded bool `json:"excluded"`
}

// Games lists the games of all campaigns with the current selection.
func Games(r *web.Request) *web.Response {
	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	return web.JSON(map[string]any{"games": gamesFor(r, id), "settings": CurrentSettings(r)})
}

// CurrentGames builds the game list for Inertia pages.
func CurrentGames(r *web.Request) []GameView {
	id, err := resolveAccount(r)
	if err != nil {
		id, _ = services.From(r).Miner.DefaultAccountID(r)
	}

	return gamesFor(r, id)
}

// gamesFor builds the game list of one account.
func gamesFor(r *web.Request, accountID int64) []GameView {
	snapshot := services.From(r).Miner.Snapshot(r, accountID)
	settings := CurrentSettings(r)

	games := make([]GameView, 0, len(snapshot.Games))
	for _, game := range snapshot.Games {
		games = append(games, GameView{
			Game:     game,
			Priority: contains(settings.Priority, game.Name),
			Excluded: contains(settings.Exclude, game.Name),
		})
	}

	return games
}

// CurrentSettings reads the stored settings for Inertia pages, falling back to
// the defaults.
func CurrentSettings(r *web.Request) miner.Settings {
	id, err := resolveAccount(r)
	if err != nil {
		id, _ = services.From(r).Miner.DefaultAccountID(r)
	}

	return settingsFor(r, id)
}

// Settings returns the stored settings.
func Settings(r *web.Request) *web.Response {
	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	return web.JSON(settingsFor(r, id))
}

// settingsFor reads one account's stored settings. A guest reads the settings
// too, so anything that is a credential leaves here hidden.
func settingsFor(r *web.Request, accountID int64) miner.Settings {
	settings, err := services.From(r).Miner.Settings(r, accountID)
	if err != nil {
		settings = miner.DefaultSettings()
	}

	return visibleSettings(r, settings)
}

// visibleSettings hides the parts of the settings a guest may not read. A proxy
// URL carries the proxy account's password, which is a credential like any
// other: an admin reads it, a guest sees only the host.
func visibleSettings(r *web.Request, settings miner.Settings) miner.Settings {
	if access.CanWrite(access.IdentityOf(r)) {
		return settings
	}

	settings.Proxy = redactURL(settings.Proxy)

	return settings
}

// redactURL keeps a URL's host and drops its user name and password.
func redactURL(raw string) string {
	if raw == "" {
		return ""
	}

	parsed, err := url.Parse(raw)
	if err != nil || parsed.User == nil {
		return raw
	}

	parsed.User = url.User("redacted")

	return parsed.String()
}

// UpdateSettings stores new settings.
func UpdateSettings(r *web.Request) *web.Response {
	form, err := r.Validate[settingsInput]()
	if err != nil {
		return web.Fail(err)
	}

	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	// A partial body overrides only the keys it names. Without this, a client
	// that sends one field would reset every other setting to its default.
	settings, err := services.From(r).Miner.Settings(r, id)
	if err != nil {
		return web.Fail(err)
	}

	if value, ok := form.PriorityMode.Get(); ok && value != nil {
		settings.PriorityMode = *value
	}

	if value, ok := form.Priority.Get(); ok {
		settings.Priority = clean(value)
	}

	if value, ok := form.Exclude.Get(); ok {
		settings.Exclude = clean(value)
	}

	if value, ok := form.BadgesEmotes.Get(); ok {
		settings.EnableBadgesEmotes = value
	}

	if value, ok := form.DropsCheck.Get(); ok {
		settings.AvailableDropsCheck = value
	}

	if value, ok := form.ConnectionQuality.Get(); ok {
		settings.ConnectionQuality = value
	}

	if value, ok := form.RefreshInterval.Get(); ok {
		settings.RefreshInterval = value
	}

	// A null proxy clears it; a missing one keeps what the account had.
	if value, ok := form.Proxy.Get(); ok {
		settings.Proxy = ""

		if value != nil {
			settings.Proxy = *value
		}
	}

	if value, ok := form.Language.Get(); ok && value != nil {
		settings.Language = *value
	}

	if err := services.From(r).Miner.UpdateSettings(r, id, settings); err != nil {
		return web.Fail(err)
	}

	return web.JSON(settings.Normalize())
}

// Start resumes mining.
func Start(r *web.Request) *web.Response {
	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	return startAccount(r, id)
}

// Stop stops mining and keeps the account stopped across a restart.
func Stop(r *web.Request) *web.Response {
	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	return stopAccount(r, id)
}

// Refresh reloads the cookie jar and fetches the inventory again.
func Refresh(r *web.Request) *web.Response {
	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	return refreshAccount(r, id)
}

// startAccount starts the account's mining loop and clears the stopped flag.
func startAccount(r *web.Request, accountID int64) *web.Response {
	services.From(r).Miner.StartAccount(r, accountID)

	return web.JSON(map[string]string{"state": "running"})
}

// stopAccount stops the account's mining loop and stores the choice, so the
// account stays stopped across a restart.
func stopAccount(r *web.Request, accountID int64) *web.Response {
	services.From(r).Miner.StopAccount(r, accountID)

	return web.JSON(map[string]string{"state": "stopped"})
}

// refreshAccount reloads the account's cookie jar and inventory.
func refreshAccount(r *web.Request, accountID int64) *web.Response {
	if err := services.From(r).Miner.Reload(r, accountID); err != nil {
		return web.JSON(map[string]any{"ok": false, "error": err.Error()})
	}

	return web.JSON(map[string]any{"ok": true})
}

// Claims lists recent claims.
func Claims(r *web.Request) *web.Response {
	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))

	claims, err := services.From(r).Miner.Claims(r, id, limit)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]any{"claims": claims})
}

// Logs returns log lines after the given ID, for polling clients.
func Logs(r *web.Request) *web.Response {
	buffer, response, ok := logTarget(r)
	if !ok {
		return response
	}

	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))

	return web.JSON(map[string]any{"entries": buffer.Entries(after, limit)})
}

// logTarget resolves the log buffer a request reads. account=0 is the system
// stream; anything else must name an existing account.
func logTarget(r *web.Request) (*miner.LogBuffer, *web.Response, bool) {
	if r.URL.Query().Get("account") == "0" {
		return services.From(r).Miner.SystemLog(), nil, true
	}

	id, response, ok := accountOr404(r)
	if !ok {
		return nil, response, false
	}

	return services.From(r).Miner.Log(id), nil, true
}

// CurrentLogs builds the log entries for Inertia pages, and names the account
// they came from, so the page can stream the same account instead of guessing
// from the address bar.
func CurrentLogs(r *web.Request, after int64, limit int) (int64, []miner.LogEntry) {
	id, err := resolveAccount(r)
	if err != nil {
		id, _ = services.From(r).Miner.DefaultAccountID(r)
	}

	return id, services.From(r).Miner.Log(id).Entries(after, limit)
}

// LogStream streams log lines as server-sent events, so the browser shows new
// lines without polling.
func LogStream(r *web.Request) *web.Response {
	buffer, response, ok := logTarget(r)
	if !ok {
		return response
	}

	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)

	channel, stop := buffer.Watch()

	// The producer releases the watcher too, but a stream the framework drops
	// before it runs would otherwise keep the subscription forever.
	go func() {
		<-r.Context().Done()
		stop()
	}()

	response = web.Stream(func(w io.Writer) error {
		defer stop()

		write := func(entry miner.LogEntry) error {
			payload, err := json.Marshal(entry)
			if err != nil {
				return err
			}

			if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
				return err
			}

			return nil
		}

		for _, entry := range buffer.Entries(after, 200) {
			if err := write(entry); err != nil {
				return err
			}
		}

		idle := time.NewTimer(15 * time.Second)
		defer idle.Stop()

		for {
			select {
			case <-r.Context().Done():
				return nil
			case <-idle.C:
				// A comment frame keeps the connection open through proxies.
				if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
					return err
				}

				idle.Reset(15 * time.Second)
			case entry, ok := <-channel:
				if !ok {
					return nil
				}

				if entry.ID <= after {
					continue
				}

				if err := write(entry); err != nil {
					return err
				}
			}
		}
	})

	response.Header.Set("Content-Type", "text/event-stream")
	response.Header.Set("Cache-Control", "no-cache")
	response.Header.Set("Connection", "keep-alive")

	return response
}

// StartDeviceLogin begins the Twitch device login: the person opens the
// verification page and enters the code the interface shows.
func StartDeviceLogin(r *web.Request) *web.Response {
	id, err := resolveAccount(r)
	if err != nil {
		return web.Abortf(http.StatusNotFound, "%s", err.Error())
	}

	state, _ := services.From(r).Miner.StartDeviceLogin(r, id)

	// One shape for the caller: the state carries its own status and reason.
	return web.JSON(state)
}

// DeviceLoginState reports the device login flow's progress.
func DeviceLoginState(r *web.Request) *web.Response {
	if !access.CanWrite(access.IdentityOf(r)) {
		return web.Abortf(http.StatusForbidden, "%s", "only an admin can read the device code")
	}

	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	return web.JSON(services.From(r).Miner.DeviceLogin(r, id))
}

// CancelDeviceLogin stops waiting for the person to enter the code.
func CancelDeviceLogin(r *web.Request) *web.Response {
	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	services.From(r).Miner.CancelDeviceLogin(r, id)

	return web.JSON(map[string]any{"status": "idle"})
}

// Logout revokes the account's token and removes its cookie jar.
func Logout(r *web.Request) *web.Response {
	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	return logoutAccount(r, id)
}

// logoutAccount revokes and removes the account's cookie jar.
func logoutAccount(r *web.Request, accountID int64) *web.Response {
	if err := services.From(r).Miner.Logout(r, accountID); err != nil {
		return web.JSON(map[string]any{"ok": false, "error": err.Error()})
	}

	return web.JSON(map[string]any{"ok": true})
}

// Cookies stores a cookie jar sent as JSON, a form field, or a file upload,
// then logs in with it.
func Cookies(r *web.Request) *web.Response {
	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	return cookiesForAccount(r, id)
}

// cookiesForAccount validates and stores the jar for one account.
func cookiesForAccount(r *web.Request, accountID int64) *web.Response {
	raw, err := cookieBytes(r)
	if err != nil {
		return web.Abortf(http.StatusUnprocessableEntity, "%s", err.Error())
	}

	identity, err := services.From(r).Miner.Login(r, accountID, raw)
	if err != nil {
		return web.JSON(map[string]any{"ok": false, "error": err.Error()})
	}

	return web.JSON(map[string]any{
		"ok":      true,
		"login":   identity.Login,
		"user_id": identity.UserID,
	})
}

// AccountCookies stores the jar for the account in the path.
func AccountCookies(r *web.Request) *web.Response {
	account, err := model.FromRoute[models.Account](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	return cookiesForAccount(r, account.ID)
}

// AccountLogout revokes and removes the account's cookie jar.
func AccountLogout(r *web.Request) *web.Response {
	account, err := model.FromRoute[models.Account](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	return logoutAccount(r, account.ID)
}

// AccountStart resumes the account's mining loop.
func AccountStart(r *web.Request) *web.Response {
	account, err := model.FromRoute[models.Account](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	return startAccount(r, account.ID)
}

// AccountStop stops the account's mining loop.
func AccountStop(r *web.Request) *web.Response {
	account, err := model.FromRoute[models.Account](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	return stopAccount(r, account.ID)
}

// AccountRefresh reloads the account's cookie jar and inventory.
func AccountRefresh(r *web.Request) *web.Response {
	account, err := model.FromRoute[models.Account](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	return refreshAccount(r, account.ID)
}

// AccountStartDeviceLogin begins the device login for the account in the path.
func AccountStartDeviceLogin(r *web.Request) *web.Response {
	account, err := model.FromRoute[models.Account](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	state, _ := services.From(r).Miner.StartDeviceLogin(r, account.ID)

	return web.JSON(state)
}

// AccountDeviceLoginState reports the account's device login flow.
func AccountDeviceLoginState(r *web.Request) *web.Response {
	if !access.CanWrite(access.IdentityOf(r)) {
		return web.Abortf(http.StatusForbidden, "%s", "only an admin can read the device code")
	}

	account, err := model.FromRoute[models.Account](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(services.From(r).Miner.DeviceLogin(r, account.ID))
}

// AccountCancelDeviceLogin stops the account's device login flow.
func AccountCancelDeviceLogin(r *web.Request) *web.Response {
	account, err := model.FromRoute[models.Account](r, "account")
	if err != nil {
		return web.Fail(err)
	}

	services.From(r).Miner.CancelDeviceLogin(r, account.ID)

	return web.JSON(map[string]any{"status": "idle"})
}

// cookieBytes reads a cookie jar from an upload, the "cookie" field, or the
// raw request body.
func cookieBytes(r *web.Request) ([]byte, error) {
	var form struct {
		Cookie *web.Upload `json:"cookie_file"`
		Jar    string      `json:"cookie"`
	}

	_ = r.BindInto(&form)

	if form.Cookie != nil {
		file, err := form.Cookie.Open()
		if err != nil {
			return nil, fmt.Errorf("open upload: %w", err)
		}
		defer file.Close()

		raw := make([]byte, 0, 8<<10)
		buf := make([]byte, 8<<10)

		for {
			n, err := file.Read(buf)
			raw = append(raw, buf[:n]...)

			if err != nil {
				break
			}
		}

		return raw, nil
	}

	if strings.TrimSpace(form.Jar) != "" {
		return []byte(form.Jar), nil
	}

	raw := make([]byte, 0, 8<<10)
	if r.Body != nil {
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err == nil {
			raw = append(raw, body...)
		}
	}

	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, fmt.Errorf("no cookie jar in the request")
	}

	return raw, nil
}

// settingsInput is the validated body of a settings update. Every field is
// Sometimes, so a request may name one setting and leave the rest alone.
type settingsInput struct {
	PriorityMode      validation.Sometimes[*string]  `json:"priority_mode"`
	Priority          validation.Sometimes[[]string] `json:"priority"`
	Exclude           validation.Sometimes[[]string] `json:"exclude"`
	BadgesEmotes      validation.Sometimes[bool]     `json:"enable_badges_emotes"`
	DropsCheck        validation.Sometimes[bool]     `json:"available_drops_check"`
	ConnectionQuality validation.Sometimes[int]      `json:"connection_quality"`
	RefreshInterval   validation.Sometimes[int]      `json:"refresh_interval"`
	Proxy             validation.Sometimes[*string]  `json:"proxy"`
	Language          validation.Sometimes[*string]  `json:"language"`
}

// watchChannelInput is the validated body of a manual channel switch.
type watchChannelInput struct {
	ID string `json:"id"`
}

func clean(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}

	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}

		seen[value] = true
		out = append(out, value)
	}

	return out
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}

	return false
}

// Diagnostics reports build and runtime facts for a bug report. It never
// includes the cookie jar contents or the token.
func Diagnostics(r *web.Request) *web.Response {
	id, response, ok := accountOr404(r)
	if !ok {
		return response
	}

	service := services.From(r).Miner
	snapshot := service.Snapshot(r, id)

	return web.JSON(map[string]any{
		"build": buildInfo(),
		"miner": map[string]any{
			"running":      service.Running(id),
			"state":        snapshot.State,
			"detail":       snapshot.Detail,
			"last_error":   snapshot.LastError,
			"last_refresh": snapshot.LastRefresh,
		},
		"cookie": service.JarInfo(r, id),
		"server": map[string]any{
			"go":       runtime.Version(),
			"platform": runtime.GOOS + "/" + runtime.GOARCH,
			"pid":      os.Getpid(),
		},
	})
}

// NoAccounts reports whether no account exists yet.
func NoAccounts(r *web.Request) bool {
	_, err := services.From(r).Miner.DefaultAccountID(r)

	return errors.Is(err, minerapp.ErrNoAccount)
}

// buildInfo reads the module version and VCS revision Go stamped into the
// binary.
// version is the tag a release was built from, set by the build with
// -ldflags "-X app/handlers/api.version=v1.2.3".
var version string

// Version is the version this binary reports: the tag a release was built from,
// or the module version of a build from a checkout.
func Version() string {
	info := buildInfo()

	return info["version"]
}

func buildInfo() map[string]string {
	info := map[string]string{}

	build, ok := debug.ReadBuildInfo()
	if !ok {
		return info
	}

	info["version"] = build.Main.Version
	info["module"] = build.Main.Path

	// A release is built from a checkout, where the module version reads
	// "(devel)"; the workflow stamps the tag instead.
	if version != "" {
		info["version"] = version
	}

	for _, setting := range build.Settings {
		switch setting.Key {
		case "vcs.revision":
			info["revision"] = setting.Value
		case "vcs.time":
			info["built"] = setting.Value
		case "vcs.modified":
			info["dirty"] = setting.Value
		}
	}

	return info
}
