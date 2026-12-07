package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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
