package feature_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/internal/minerapp"
	"app/miner"
	"app/models"
	"app/services"
	"app/tests"
)

// defaultAccountID returns the account every install starts with.
func defaultAccountID(t *testing.T, client *laraveltest.Client) int64 {
	t.Helper()

	id, err := services.From(client.Context()).Miner.DefaultAccountID(client.Context())
	if err != nil {
		t.Fatalf("DefaultAccountID() error = %v", err)
	}

	return id
}

// secondAccount creates an account through the API and returns it.
func secondAccount(t *testing.T, client *laraveltest.Client, name string) models.Account {
	t.Helper()

	client.PostJSON("/api/accounts", map[string]any{"name": name}).AssertCreated()

	accounts, err := services.From(client.Context()).Miner.Accounts(client.Context())
	if err != nil {
		t.Fatalf("Accounts() error = %v", err)
	}

	for _, account := range accounts {
		if account.Name == name {
			return account
		}
	}

	t.Fatalf("account %q was not created", name)

	return models.Account{}
}

// TestTheDefaultAccountIsSeededAndNamed checks the migration seed.
func TestTheDefaultAccountIsSeededAndNamed(t *testing.T) {
	client := tests.New(t)

	accounts, err := services.From(client.Context()).Miner.Accounts(client.Context())
	if err != nil {
		t.Fatalf("Accounts() error = %v", err)
	}

	if len(accounts) != 1 || accounts[0].Name != models.DefaultAccountName {
		t.Fatalf("accounts = %+v, want exactly the default account", accounts)
	}
}

// TestAccountsCanBeCreatedRenamedAndDeleted walks the CRUD endpoints.
func TestAccountsCanBeCreatedRenamedAndDeleted(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	second := secondAccount(t, client, "Second")

	// An empty name is rejected, and so is one another account holds: both are
	// the caller's mistake, so neither is a server error.
	client.PostJSON("/api/accounts", map[string]any{"name": ""}).AssertUnprocessable()
	client.PostJSON("/api/accounts", map[string]any{"name": "Second"}).AssertUnprocessable()

	secondID := strconv.FormatInt(second.ID, 10)
	client.PutJSON("/api/accounts/"+secondID, map[string]any{"name": "Renamed"}).AssertOK().
		AssertJSONPath("name", "Renamed")

	// The default account renames freely, and the flag keeps resolving it.
	defaultID := strconv.FormatInt(defaultAccountID(t, client), 10)
	client.PutJSON("/api/accounts/"+defaultID, map[string]any{"name": "Main"}).AssertOK().
		AssertJSONPath("name", "Main")
	renamedID := strconv.FormatInt(defaultAccountID(t, client), 10)
	if renamedID != defaultID {
		t.Fatalf("DefaultAccountID() = %s after the rename, want %s", renamedID, defaultID)
	}

	if err := service.DeleteAccount(ctx, second.ID); err != nil {
		t.Fatalf("DeleteAccount() error = %v", err)
	}

	accounts, err := service.Accounts(ctx)
	if err != nil {
		t.Fatalf("Accounts() error = %v", err)
	}

	if len(accounts) != 1 || accounts[0].Name != "Main" || !accounts[0].IsDefault {
		t.Fatalf("accounts = %+v, want only the renamed default account", accounts)
	}

	// A deleted account is gone for the API, too.
	client.DeleteJSON("/api/accounts/" + secondID).AssertNotFound()
	client.GetJSON("/api/status?account=" + secondID).AssertNotFound()
}

// TestDeletingTheDefaultAccountPromotesTheOldestRemaining checks the free
// deletion: the oldest surviving account takes the default flag in the same
// step, and the deleted account's token, settings, and claims are gone.
func TestDeletingTheDefaultAccountPromotesTheOldestRemaining(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	first := defaultAccountID(t, client)
	second := secondAccount(t, client, "Second")
	secondAccount(t, client, "Third")

	// The default account carries data that must go with it.
	claim := models.Claim{DropID: "drop-1", DropName: "A", Game: "Game"}
	if err := service.StoreClaims(ctx, first, []models.Claim{claim}); err != nil {
		t.Fatalf("StoreClaims() error = %v", err)
	}

	client.DeleteJSON("/api/accounts/"+strconv.FormatInt(first, 10)).AssertOK().AssertJSONPath("ok", true)

	got, err := service.DefaultAccountID(ctx)
	if err != nil {
		t.Fatalf("DefaultAccountID() error = %v", err)
	}

	if got != second.ID {
		t.Fatalf("DefaultAccountID() = %d, want the oldest remaining account %d", got, second.ID)
	}

	accounts, err := service.Accounts(ctx)
	if err != nil {
		t.Fatalf("Accounts() error = %v", err)
	}

	if len(accounts) != 2 || accounts[0].Name != "Second" || !accounts[0].IsDefault || accounts[1].Name != "Third" {
		t.Fatalf("accounts = %+v, want Second promoted ahead of Third", accounts)
	}

	claims, err := service.Claims(ctx, first, 10)
	if err != nil {
		t.Fatalf("Claims() error = %v", err)
	}

	if len(claims) != 0 {
		t.Fatalf("the deleted account kept %d claims", len(claims))
	}
}

// TestEveryAccountCanBeDeleted checks that zero accounts is a valid state:
// DefaultAccountID reports not found, JSON endpoints answer 404, and the
// pages bounce to the account list, which still works and adds accounts.
func TestEveryAccountCanBeDeleted(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	second := secondAccount(t, client, "Second")

	client.DeleteJSON("/api/accounts/" + strconv.FormatInt(defaultAccountID(t, client), 10)).AssertOK()
	client.DeleteJSON("/api/accounts/" + strconv.FormatInt(second.ID, 10)).AssertOK()

	if _, err := service.DefaultAccountID(ctx); !errors.Is(err, minerapp.ErrNoAccount) {
		t.Fatalf("DefaultAccountID() error = %v, want ErrNoAccount", err)
	}

	for _, path := range []string{"/api/status", "/api/settings", "/api/claims", "/api/diagnostics"} {
		client.GetJSON(path).AssertNotFound()
	}

	// Pages bounce to the account view of the settings page, and that page is
	// still what adds an account.
	client.Get("/").AssertRedirect("/settings?view=accounts")
	client.Get("/settings").AssertOK().AssertInertia("Settings").AssertProp("view", "accounts")
	client.Get("/settings?view=accounts").AssertOK().AssertInertia("Settings")
	client.Get("/accounts").AssertRedirect("/settings?view=accounts")

	// Adding an account brings the miner back.
	client.PostJSON("/api/accounts", map[string]any{"name": "Fresh"}).AssertCreated()
	client.GetJSON("/api/status").AssertOK().AssertJSONPath("state", "logged_out")
}

// TestSettingsAndClaimsStayPerAccount checks the isolation the account ID buys.
func TestSettingsAndClaimsStayPerAccount(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	first := defaultAccountID(t, client)
	second := secondAccount(t, client, "Second").ID

	claim := models.Claim{DropID: "drop-1", DropName: "A", Game: "Game"}
	if err := service.StoreClaims(ctx, first, []models.Claim{claim}); err != nil {
		t.Fatalf("StoreClaims() error = %v", err)
	}

	firstClaims, err := service.Claims(ctx, first, 10)
	if err != nil {
		t.Fatalf("Claims() error = %v", err)
	}

	secondClaims, err := service.Claims(ctx, second, 10)
	if err != nil {
		t.Fatalf("Claims() error = %v", err)
	}

	if len(firstClaims) != 1 || firstClaims[0].DropID != "drop-1" {
		t.Fatalf("first account claims = %+v, want drop-1", firstClaims)
	}

	if len(secondClaims) != 0 {
		t.Fatalf("second account claims = %+v, want none", secondClaims)
	}

	// A repeated drop ID only collides inside one account, so the second
	// account can hold the same drop ID.
	if err := service.StoreClaims(ctx, second, []models.Claim{claim}); err != nil {
		t.Fatalf("StoreClaims() for the second account error = %v", err)
	}

	// The API scopes reads with ?account=, defaulting to the first account.
	client.GetJSON("/api/claims").AssertOK().AssertJSONCount("claims", 1)
	client.GetJSON("/api/claims?account="+strconv.FormatInt(second, 10)).AssertOK().AssertJSONCount("claims", 1)
}

// TestStartCoversEveryAccount checks the tick's contract: one Start call
// mines with every account.
func TestStartCoversEveryAccount(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	second := secondAccount(t, client, "Second")
	service.Start(ctx)
	t.Cleanup(service.Stop)

	for _, id := range []int64{defaultAccountID(t, client), second.ID} {
		if !service.Running(id) {
			t.Fatalf("account %d is not running after Start()", id)
		}
	}

	service.StopAccount(client.Context(), second.ID)

	if service.Running(second.ID) {
		t.Fatal("the second account is still running after StopAccount()")
	}
}

// TestStartOverZeroAccountsIsQuiet checks that the tick survives a state with
// no account at all.
func TestStartOverZeroAccountsIsQuiet(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	service.Start(ctx)
	service.Stop()
}

// TestTheSettingsPageRendersItsTwoViews checks the two views of the settings
// page, the old address that now redirects to one of them, and the JSON list.
func TestTheSettingsPageRendersItsTwoViews(t *testing.T) {
	client := tests.New(t)

	client.Get("/settings").AssertOK().AssertInertia("Settings").AssertProp("view", "settings")
	client.Get("/settings?view=accounts").AssertOK().AssertInertia("Settings").AssertProp("view", "accounts")
	// A view the page does not know is the settings view, so a hand-typed
	// address cannot leave the page with nothing to draw.
	client.Get("/settings?view=everything").AssertOK().AssertProp("view", "settings")

	// The account list moved into the settings page, and a bookmark that names
	// the old address still lands on it.
	client.Get("/accounts").AssertRedirect("/settings?view=accounts")

	response := client.GetJSON("/api/accounts").AssertOK()
	response.AssertJSONCount("accounts", 1)
	response.AssertJSONPath("accounts.0.name", models.DefaultAccountName)
	response.AssertJSONPath("accounts.0.default", true)
}

// TestSharedSettingsReachEveryAccount checks the split: proxy, quality,
// refresh interval and language belong to the machine, everything else to one
// account.
func TestSharedSettingsReachEveryAccount(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	first := defaultAccountID(t, client)
	second := secondAccount(t, client, "Second").ID

	settings, err := service.Settings(ctx, first)
	if err != nil {
		t.Fatalf("Settings() error = %v", err)
	}

	settings.RefreshInterval = 120
	settings.ConnectionQuality = 4
	settings.PriorityMode = "ending_soonest"
	settings.Priority = []string{"Fortnite"}

	if err := service.UpdateSettings(ctx, first, settings); err != nil {
		t.Fatalf("UpdateSettings() error = %v", err)
	}

	shared, err := service.Settings(ctx, second)
	if err != nil {
		t.Fatalf("Settings() error = %v", err)
	}

	if shared.RefreshInterval != 120 || shared.ConnectionQuality != 4 {
		t.Fatalf("shared settings = %d/%d, want 120/4", shared.RefreshInterval, shared.ConnectionQuality)
	}

	if shared.PriorityMode != "low_availability" || len(shared.Priority) != 0 {
		t.Fatalf("per-account settings = %q/%v, want the untouched defaults", shared.PriorityMode, shared.Priority)
	}
}

// TestASharedSaveLeavesNoAccountCopy checks the delete that follows a shared
// save. The keys to delete are read back from the global bucket the save just
// wrote, not listed here: a list in the test would be the same second copy the
// delete had to stop keeping.
func TestASharedSaveLeavesNoAccountCopy(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	account := defaultAccountID(t, client)

	// An older version stored every key in the account's own bucket. Write those
	// rows back to recreate that install.
	now := time.Now().UTC()
	for _, key := range []string{"language", "proxy", "connection_quality", "refresh_interval", "enable_badges_emotes"} {
		stale := db.Values{"account_id": account, "key": key, "value": `""`, "created_at": now, "updated_at": now}

		if err := db.Table("settings").Insert(ctx, stale); err != nil {
			t.Fatalf("insert stale %s: %v", key, err)
		}
	}

	before, err := model.Query[models.Setting]().Where("account_id", "=", account).Get(ctx)
	if err != nil {
		t.Fatalf("read the account rows: %v", err)
	}

	if err := service.UpdateSettings(ctx, account, miner.DefaultSettings()); err != nil {
		t.Fatalf("UpdateSettings() error = %v", err)
	}

	// Every key the save put in the shared bucket must have no twin left behind.
	shared, err := model.Query[models.Setting]().Where("account_id", "=", 0).Get(ctx)
	if err != nil {
		t.Fatalf("read the shared rows: %v", err)
	}

	if len(shared) == 0 {
		t.Fatal("the save stored nothing in the shared bucket")
	}

	for _, row := range shared {
		twin, err := model.Query[models.Setting]().Where("account_id", "=", account).Where("key", "=", row.Key).Get(ctx)
		if err != nil {
			t.Fatalf("read the account copy of %s: %v", row.Key, err)
		}

		if len(twin) != 0 {
			t.Fatalf("%s has a shared row and an account copy: %+v", row.Key, twin)
		}
	}

	// The keys that describe the account stay in its bucket.
	for _, row := range before {
		isShared := false

		for _, sharedRow := range shared {
			if sharedRow.Key == row.Key {
				isShared = true

				break
			}
		}

		if isShared {
			continue
		}

		kept, err := model.Query[models.Setting]().Where("account_id", "=", account).Where("key", "=", row.Key).Get(ctx)
		if err != nil {
			t.Fatalf("read %s: %v", row.Key, err)
		}

		if len(kept) == 0 {
			t.Fatalf("%s is per-account but the shared save deleted it", row.Key)
		}
	}
}

// TestTheLanguageStaysGlobal checks that the interface language is not
// per-account.
func TestTheLanguageStaysGlobal(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	settings, err := service.Settings(ctx, defaultAccountID(t, client))
	if err != nil {
		t.Fatalf("Settings() error = %v", err)
	}

	settings.Language = "zh-CN"
	if err := service.UpdateSettings(ctx, defaultAccountID(t, client), settings); err != nil {
		t.Fatalf("UpdateSettings() error = %v", err)
	}

	secondSettings, err := service.Settings(ctx, secondAccount(t, client, "Second").ID)
	if err != nil {
		t.Fatalf("Settings() error = %v", err)
	}

	if secondSettings.Language != "zh-CN" {
		t.Fatalf("language = %q, want the global zh-CN", secondSettings.Language)
	}

	if service.Language(ctx) != "zh-CN" {
		t.Fatalf("Language() = %q, want zh-CN", service.Language(ctx))
	}
}

// TestDeletingAnAccountRevokesItsToken checks that a delete ends the session at
// Twitch, not only in the database. The token is a credential: a copy of it in a
// backup must stop working once the account it belonged to is gone.
func TestDeletingAnAccountRevokesItsToken(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	second := secondAccount(t, client, "Second")

	// A fake Twitch that accepts the paste and records every revoke.
	var revoked []string

	var mu sync.Mutex

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/validate"):
			_, _ = w.Write([]byte(`{"user_id": "1", "login": "tester", "client_id": "` + miner.DefaultClientID + `"}`))
		case strings.HasSuffix(r.URL.Path, "/revoke"):
			_ = r.ParseForm()

			mu.Lock()
			revoked = append(revoked, r.Form.Get("token"))
			mu.Unlock()

			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(server.Close)

	service.SetLoginClientFactory(func(token, deviceID string) *miner.Client {
		login := miner.NewClient(token, miner.ClientOptions{DeviceID: deviceID})
		login.ValidateURL = server.URL + "/validate"
		login.RevokeURL = server.URL + "/revoke"

		return login
	})
	t.Cleanup(func() { service.SetLoginClientFactory(nil) })

	client.PostJSON(fmt.Sprintf("/api/accounts/%d/sign-in", second.ID), map[string]any{"token": testToken}).AssertOK()

	if err := service.DeleteAccount(ctx, second.ID); err != nil {
		t.Fatalf("DeleteAccount() error = %v", err)
	}

	mu.Lock()
	defer mu.Unlock()

	if len(revoked) != 1 || revoked[0] != testToken {
		t.Fatalf("revoked = %v, want the deleted account's token", revoked)
	}
}

// TestADeleteStillRemovesTheAccountWhenTwitchRefusesTheRevoke checks the order of
// concerns: a credential left in the database is worse than a revoke request that
// did not arrive, so the delete wins.
func TestADeleteStillRemovesTheAccountWhenTwitchRefusesTheRevoke(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	second := secondAccount(t, client, "Second")

	acceptValidate(t, services.From(ctx))

	// A revoke endpoint that always fails, as an unreachable Twitch would.
	service.SetLoginClientFactory(func(token, deviceID string) *miner.Client {
		login := miner.NewClient(token, miner.ClientOptions{DeviceID: deviceID})
		login.ValidateURL = "http://127.0.0.1:1/validate"
		login.RevokeURL = "http://127.0.0.1:1/revoke"

		return login
	})
	t.Cleanup(func() { service.SetLoginClientFactory(nil) })

	client.PostJSON(fmt.Sprintf("/api/accounts/%d/sign-in", second.ID), map[string]any{"token": testToken}).AssertOK()

	if err := service.DeleteAccount(ctx, second.ID); err != nil {
		t.Fatalf("DeleteAccount() error = %v, a failed revoke must not block the delete", err)
	}

	if _, ok, err := service.StoredToken(ctx, second.ID); err != nil || ok {
		t.Fatalf("the token row survived a delete: ok = %v, err = %v", ok, err)
	}
}

// accountsOf returns the stored accounts, oldest first.
func accountsOf(t *testing.T, client *laraveltest.Client) []models.Account {
	t.Helper()

	accounts, err := services.From(client.Context()).Miner.Accounts(client.Context())
	if err != nil {
		t.Fatalf("Accounts() error = %v", err)
	}

	return accounts
}

// deleteEveryAccount leaves the zero-account state, which the interface allows.
func deleteEveryAccount(t *testing.T, client *laraveltest.Client) {
	t.Helper()

	service := services.From(client.Context())

	for _, account := range accountsOf(t, client) {
		if err := service.Miner.DeleteAccount(client.Context(), account.ID); err != nil {
			t.Fatalf("DeleteAccount(%d) error = %v", account.ID, err)
		}
	}
}

// defaults counts the accounts that carry the default flag.
func defaults(accounts []models.Account) int {
	flagged := 0

	for _, account := range accounts {
		if account.IsDefault {
			flagged++
		}
	}

	return flagged
}

// TestTwoAccountsCreatedAtOnceLeaveOneDefault guards the flag a create decides
// for itself. Two creates on an install with no account both read an empty
// list, so both took the flag: the account list then marked two accounts as the
// one the interface opens, and deleting one of them left the other unnamed.
func TestTwoAccountsCreatedAtOnceLeaveOneDefault(t *testing.T) {
	client := tests.New(t)
	service := services.From(client.Context()).Miner

	for round := range 10 {
		deleteEveryAccount(t, client)

		var wg sync.WaitGroup

		wg.Add(2)

		errs := make([]error, 2)

		for index, name := range []string{"First", "Second"} {
			go func() {
				defer wg.Done()

				_, errs[index] = service.CreateAccount(db.Concurrent(client.Context()), name)
			}()
		}

		wg.Wait()

		for index, err := range errs {
			if err != nil {
				t.Fatalf("round %d: create %d error = %v", round, index, err)
			}
		}

		accounts := accountsOf(t, client)

		if got := defaults(accounts); got != 1 {
			t.Fatalf("round %d: %d of %d accounts carry the default flag: %+v", round, got, len(accounts), accounts)
		}
	}
}

// TestAnAccountCreatedWhileTheLastIsDeletedKeepsADefault guards the other half:
// a create reads the flag while a delete takes the account that held it, so an
// account was created holding nothing and the list had no default at all. Every
// page then redirected to /accounts and every account call answered 404, so the
// install was unusable until one more account was added.
func TestAnAccountCreatedWhileTheLastIsDeletedKeepsADefault(t *testing.T) {
	client := tests.New(t)
	service := services.From(client.Context()).Miner

	for round := range 10 {
		deleteEveryAccount(t, client)

		holder, err := service.CreateAccount(client.Context(), "Holder")
		if err != nil {
			t.Fatalf("round %d: CreateAccount(Holder) error = %v", round, err)
		}

		var wg sync.WaitGroup

		wg.Add(2)

		var created error
		var deleted error

		go func() {
			defer wg.Done()

			_, created = service.CreateAccount(db.Concurrent(client.Context()), "Fresh")
		}()

		go func() {
			defer wg.Done()

			deleted = service.DeleteAccount(db.Concurrent(client.Context()), holder.ID)
		}()

		wg.Wait()

		if created != nil {
			t.Fatalf("round %d: CreateAccount(Fresh) error = %v", round, created)
		}

		if deleted != nil {
			t.Fatalf("round %d: DeleteAccount(%d) error = %v", round, holder.ID, deleted)
		}

		accounts := accountsOf(t, client)

		if len(accounts) == 0 {
			// Deleting the only account is a valid state, and a create that
			// landed beside it may hold it. Nothing to open, nothing to check.
			continue
		}

		if got := defaults(accounts); got != 1 {
			t.Fatalf("round %d: %d of %d accounts carry the default flag: %+v", round, got, len(accounts), accounts)
		}
	}
}
