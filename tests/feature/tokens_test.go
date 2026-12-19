package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/miner"
	"app/models"
	"app/services"
	"app/tests"
)

// testToken is a token of the shape Twitch issues: 30 letters and digits. It is
// fake, and the fake validate endpoint accepts it.
const testToken = "superSecretToken123456789012ab"

// testSignIn is what a browser sign-in leaves in the address: the token in a
// fragment, beside a scope and a token type.
const testSignIn = "https://www.twitch.tv/#access_token=" + testToken + "&scope=&token_type=bearer"

// acceptValidate installs a login client factory whose validate call answers
// from a local fake, so pastes and logins never reach the network.
func acceptValidate(t *testing.T, service *services.Services) {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/validate"):
			_, _ = w.Write([]byte(`{"user_id": "1", "login": "tester", "client_id": "` + miner.DefaultClientID + `"}`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(server.Close)

	service.Miner.SetLoginClientFactory(func(token, deviceID string) *miner.Client {
		login := miner.NewClient(token, miner.ClientOptions{DeviceID: deviceID})
		login.ValidateURL = server.URL + "/validate"
		login.RevokeURL = server.URL + "/revoke"

		return login
	})
	t.Cleanup(func() { service.Miner.SetLoginClientFactory(nil) })
}

// TestTokensLiveInTheDatabaseAndNeverOnTheAccountJSON checks the token store: a
// sign-in writes one row for that account, a second sign-in replaces it, other
// accounts see nothing, and no response ever carries the text.
func TestTokensLiveInTheDatabaseAndNeverOnTheAccountJSON(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)
	second := secondAccount(t, client, "Second")

	acceptValidate(t, services.From(ctx))

	client.PostJSON("/api/sign-in", map[string]any{"token": testSignIn}).AssertOK().AssertJSONPath("login", "tester")

	info := service.SignInInfo(ctx, id)
	if !info.SignedIn {
		t.Fatalf("SignInInfo() = %+v, want the account signed in", info)
	}

	if info.UpdatedAt == nil || time.Since(*info.UpdatedAt) > time.Minute {
		t.Fatalf("SignInInfo() updated_at = %v, want now", info.UpdatedAt)
	}

	// The token belongs to one account; the second account sees none.
	if service.SignInInfo(ctx, second.ID).SignedIn {
		t.Fatal("the second account sees the first account's token")
	}

	// A second sign-in replaces the row instead of adding one.
	client.PostJSON("/api/sign-in", map[string]any{"token": testToken}).AssertOK()
	client.AssertDatabaseCount("account_tokens", 1)

	// The miner signs in from the stored token.
	if got := service.Snapshot(ctx, id).Login; got != "tester" {
		t.Fatalf("login = %q, want tester", got)
	}

	// No account JSON carries the token.
	response := client.GetJSON("/api/accounts").AssertOK()
	if strings.Contains(response.Body, testToken) {
		t.Fatal("the account list leaked the token")
	}

	// The model cannot serialize the token by accident.
	encoded, err := json.Marshal(models.AccountToken{AccountID: id, Token: testToken})
	if err != nil {
		t.Fatalf("marshal AccountToken: %v", err)
	}

	if strings.Contains(string(encoded), testToken) {
		t.Fatalf("AccountToken serialized the token: %s", encoded)
	}
}

// TestLogoutClearsTheStoredToken checks that signing out deletes the row, so
// the account waits for a fresh sign-in.
func TestLogoutClearsTheStoredToken(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	acceptValidate(t, services.From(ctx))

	client.PostJSON("/api/sign-in", map[string]any{"token": testToken}).AssertOK()

	client.PostJSON("/api/logout", map[string]any{}).AssertOK().AssertJSONPath("ok", true)

	if service.SignInInfo(ctx, id).SignedIn {
		t.Fatal("the token row survived the logout")
	}

	if got := service.Snapshot(ctx, id).State; got != miner.StateLoggedOut {
		t.Fatalf("state = %q, want %q", got, miner.StateLoggedOut)
	}
}

// TestReloadingWithoutAStoredTokenLogsTheMinerOut checks the fresh state: no
// token row means the engine reports logged out, and Reload explains it.
func TestReloadingWithoutAStoredTokenLogsTheMinerOut(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	if err := service.Reload(ctx, id); err == nil {
		t.Fatal("Reload() error = nil, want the missing token error")
	}

	snapshot := service.Snapshot(ctx, id)
	if snapshot.State != miner.StateLoggedOut {
		t.Fatalf("state = %q, want %q", snapshot.State, miner.StateLoggedOut)
	}
}

// TestABadPasteLeavesTheStoredTokenIntact checks that a refused sign-in does
// not touch the token the account already mines with.
func TestABadPasteLeavesTheStoredTokenIntact(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	acceptValidate(t, services.From(ctx))

	client.PostJSON("/api/sign-in", map[string]any{"token": testToken}).AssertOK()

	// Text without a token must be refused and leave the row alone.
	client.PostJSON("/api/sign-in", map[string]any{"token": "not-a-token"}).
		AssertOK().
		AssertJSONPath("ok", false)

	token, ok, err := service.StoredToken(ctx, id)
	if err != nil || !ok || token != testToken {
		t.Fatalf("StoredToken() = %q, %v, %v, want the working token untouched", token, ok, err)
	}
}

// TestASignInStoresTheTokenNotTheAddress checks what reaches the database. A
// pasted address must be stored as the token inside it, because the address is
// not what a request carries.
func TestASignInStoresTheTokenNotTheAddress(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	id := defaultAccountID(t, client)

	acceptValidate(t, services.From(ctx))

	client.PostJSON("/api/sign-in", map[string]any{"token": testSignIn}).AssertOK()

	token, ok, err := services.From(ctx).Miner.StoredToken(ctx, id)
	if err != nil || !ok {
		t.Fatalf("StoredToken() = %v, %v", ok, err)
	}

	if token != testToken {
		t.Fatalf("the stored text is not the token from the address")
	}
}

// TestSigningInWhileStoppedKeepsTheStoppedState guards a state fact: stopping
// is a decision about the account, and a sign-in or a sign-out does not start
// it. The engine must still report stopped until someone asks for mining.
func TestSigningInWhileStoppedKeepsTheStoppedState(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	acceptValidate(t, services.From(ctx))

	client.PostJSON("/api/miner/stop", map[string]any{}).AssertOK()
	client.PostJSON("/api/sign-in", map[string]any{"token": testToken}).AssertOK().AssertJSONPath("ok", true)

	snapshot := service.Snapshot(ctx, id)
	if !snapshot.Stopped || snapshot.State != miner.StateStopped {
		t.Fatalf("after sign-in: stopped = %v state = %q, want stopped", snapshot.Stopped, snapshot.State)
	}

	client.PostJSON("/api/logout", map[string]any{}).AssertOK()

	snapshot = service.Snapshot(ctx, id)
	if !snapshot.Stopped || snapshot.State != miner.StateStopped {
		t.Fatalf("after logout: stopped = %v state = %q, want stopped", snapshot.Stopped, snapshot.State)
	}
}

// TestReloadAndSignInAtOnceLeaveTheNewTokenAndClient guards the stored token
// and the engine client as one piece. A reload that validates the old token
// while a sign-in stores a new one must not put the old client back after the
// new token is stored.
func TestReloadAndSignInAtOnceLeaveTheNewTokenAndClient(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	const newToken = "otherSecretToken123456789012ab"

	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	var blockMu sync.Mutex
	blocking := false

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/validate"):
			token := strings.TrimPrefix(r.Header.Get("Authorization"), "OAuth ")
			if token == testToken {
				blockMu.Lock()
				block := blocking
				blockMu.Unlock()

				if block {
					enteredOnce.Do(func() { close(entered) })
					<-release
				}
			}

			login, userID := "old", "1"
			if token == newToken {
				login, userID = "new", "2"
			}

			_, _ = w.Write([]byte(`{"user_id":"` + userID + `","login":"` + login + `","client_id":"` + miner.DefaultClientID + `"}`))
		case strings.HasSuffix(r.URL.Path, "/revoke"):
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(server.Close)

	service.SetLoginClientFactory(func(token, deviceID string) *miner.Client {
		login := miner.NewClient(token, miner.ClientOptions{DeviceID: deviceID, HTTPClient: server.Client()})
		login.ValidateURL = server.URL + "/validate"
		login.RevokeURL = server.URL + "/revoke"

		return login
	})
	t.Cleanup(func() { service.SetLoginClientFactory(nil) })

	// Keep the engine's live websocket off the network while the test controls
	// the OAuth calls through the fake above.
	client.PutJSON("/api/settings", map[string]any{"proxy": "http://localhost:1"}).AssertOK()
	client.PostJSON("/api/sign-in", map[string]any{"token": testToken}).AssertOK().AssertJSONPath("login", "old")

	blockMu.Lock()
	blocking = true
	blockMu.Unlock()

	var (
		wg        sync.WaitGroup
		reloadErr error
		loginErr  error
	)
	loginDone := make(chan struct{})

	wg.Add(2)

	go func() {
		defer wg.Done()
		reloadErr = service.Reload(db.Concurrent(ctx), id)
	}()

	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("reload did not reach validate")
	}

	go func() {
		defer wg.Done()
		defer close(loginDone)
		_, loginErr = service.Login(db.Concurrent(ctx), id, newToken)
	}()

	// With the two operations serialized, the sign-in waits for the reload.
	// Without it, the sign-in finishes here while the reload is held in its
	// validation, and the old client returns last.
	select {
	case <-loginDone:
	case <-time.After(100 * time.Millisecond):
	}

	close(release)
	wg.Wait()

	if reloadErr != nil {
		t.Fatalf("Reload() error = %v", reloadErr)
	}

	if loginErr != nil {
		t.Fatalf("Login() error = %v", loginErr)
	}

	token, ok, err := service.StoredToken(ctx, id)
	if err != nil || !ok || token != newToken {
		t.Fatalf("StoredToken() = %q, %v, %v; want the new token", token, ok, err)
	}

	if got := service.Snapshot(ctx, id).Login; got != "new" {
		t.Fatalf("engine login = %q, want the new client", got)
	}
}
