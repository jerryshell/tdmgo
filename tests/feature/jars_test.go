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

// validJar is a cookie jar JSON the miner accepts; the token inside is fake.
const validJar = `{"www.twitch.tv|": {"auth-token": {"value": "super-secret-token", "domain": "www.twitch.tv"}}}`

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

// TestJarsLiveInTheDatabaseAndNeverOnTheAccountJSON checks the jar store: a
// paste writes one row for that account, a repaste replaces it, other
// accounts see nothing, and no response ever carries the token.
func TestJarsLiveInTheDatabaseAndNeverOnTheAccountJSON(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)
	second := secondAccount(t, client, "Second")

	acceptValidate(t, services.From(ctx))

	client.PostJSON("/api/cookies", map[string]any{"cookie": validJar}).AssertOK().AssertJSONPath("login", "tester")

	info := service.JarInfo(ctx, id)
	if !info.Exists || info.Bytes != len(validJar) {
		t.Fatalf("JarInfo() = %+v, want the pasted jar of %d bytes", info, len(validJar))
	}

	if info.UpdatedAt == nil || time.Since(*info.UpdatedAt) > time.Minute {
		t.Fatalf("JarInfo() updated_at = %v, want now", info.UpdatedAt)
	}

	// The jar belongs to one account; the second account sees none.
	if service.JarInfo(ctx, second.ID).Exists {
		t.Fatal("the second account sees the first account's jar")
	}

	// A repaste replaces the row instead of adding one.
	client.PostJSON("/api/cookies", map[string]any{"cookie": validJar}).AssertOK()
	client.AssertDatabaseCount("account_jars", 1)

	// The miner signs in from the stored jar.
	if got := service.Snapshot(ctx, id).Login; got != "tester" {
		t.Fatalf("login = %q, want tester", got)
	}

	// No account JSON carries the jar or the token.
	response := client.GetJSON("/api/accounts").AssertOK()
	if strings.Contains(response.Body, "super-secret-token") {
		t.Fatal("the account list leaked the token")
	}

	// The model cannot serialize the jar by accident.
	encoded, err := json.Marshal(models.AccountJar{AccountID: id, Jar: validJar})
	if err != nil {
		t.Fatalf("marshal AccountJar: %v", err)
	}

	if strings.Contains(string(encoded), "super-secret-token") {
		t.Fatalf("AccountJar serialized the jar: %s", encoded)
	}
}

// TestLogoutClearsTheStoredJar checks that signing out deletes the jar row,
// so the account waits for a fresh sign-in.
func TestLogoutClearsTheStoredJar(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	acceptValidate(t, services.From(ctx))

	client.PostJSON("/api/cookies", map[string]any{"cookie": validJar}).AssertOK()

	client.PostJSON("/api/logout", map[string]any{}).AssertOK().AssertJSONPath("ok", true)

	if service.JarInfo(ctx, id).Exists {
		t.Fatal("the jar row survived the logout")
	}

	if got := service.Snapshot(ctx, id).State; got != miner.StateLoggedOut {
		t.Fatalf("state = %q, want %q", got, miner.StateLoggedOut)
	}
}

// TestReloadingWithoutAStoredJarLogsTheMinerOut checks the fresh state: no
// jar row means the engine reports logged out, and Reload explains it.
func TestReloadingWithoutAStoredJarLogsTheMinerOut(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	if err := service.Reload(ctx, id); err == nil {
		t.Fatal("Reload() error = nil, want the missing jar error")
	}

	snapshot := service.Snapshot(ctx, id)
	if snapshot.State != miner.StateLoggedOut {
		t.Fatalf("state = %q, want %q", snapshot.State, miner.StateLoggedOut)
	}
}

// TestABadPasteLeavesTheStoredJarIntact checks that a refused paste does not
// touch the jar the account already mines with.
func TestABadPasteLeavesTheStoredJarIntact(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	acceptValidate(t, services.From(ctx))

	client.PostJSON("/api/cookies", map[string]any{"cookie": validJar}).AssertOK()

	// A paste without an auth-token must be refused and leave the row alone.
	client.PostJSON("/api/cookies", map[string]any{"cookie": `{"twitch.tv|": {}}`}).AssertJSONPath("ok", false)

	info := service.JarInfo(ctx, id)
	if !info.Exists || info.Bytes != len(validJar) {
		t.Fatalf("JarInfo() = %+v, want the working jar of %d bytes untouched", info, len(validJar))
	}
}

// TestAPastedTokenBecomesAJar checks what the sign-in stores. The field takes a
// bare token, an address Twitch redirected to, or a jar; all three must leave a
// jar behind, because that is what the next start reads.
func TestAPastedTokenBecomesAJar(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	id := defaultAccountID(t, client)
	raw := "https://www.twitch.tv/#access_token=d5k3rdrlqb4daftv8vo9d31ovustfk&scope=&token_type=bearer"

	client.PostJSON("/api/cookies", map[string]string{"cookie": raw}).AssertOK()

	// The stock row is what the next start reads, so it has to be a jar.
	token, ok, err := services.From(ctx).Miner.StoredToken(ctx, id)
	if err != nil || !ok {
		t.Fatalf("StoredToken() = %v, %v", ok, err)
	}

	if !strings.HasPrefix(token, "d5k3rdrlqb4daftv8vo9d31ovustfk") {
		t.Fatalf("the stored jar holds %q, not the pasted token", token)
	}
}
