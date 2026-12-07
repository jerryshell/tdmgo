package feature_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"app/miner"
	"app/services"
	"app/tests"
)

// TestTheDeviceLoginFlowSignsTheMinerIn runs the whole device-code flow against
// a fake Twitch: the interface starts it, the person "enters" the code, the jar
// is written, and a later logout revokes and removes it.
func TestTheDeviceLoginFlowSignsTheMinerIn(t *testing.T) {
	client := tests.New(t)
	service := services.From(client.Context()).Miner
	id := defaultAccountID(t, client)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/device"):
			_, _ = w.Write([]byte(`{
				"device_code": "device-1",
				"user_code": "ABCD1234",
				"verification_uri": "https://www.twitch.tv/activate",
				"interval": 1,
				"expires_in": 60
			}`))
		case strings.HasSuffix(r.URL.Path, "/token"):
			_, _ = w.Write([]byte(`{"access_token": "token-1", "token_type": "bearer"}`))
		case strings.HasSuffix(r.URL.Path, "/validate"):
			_, _ = w.Write([]byte(`{"user_id": "1", "login": "tester", "client_id": "` + miner.DefaultClientID + `"}`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	service.SetLoginClientFactory(func(token, deviceID string) *miner.Client {
		login := miner.NewClient(token, miner.ClientOptions{DeviceID: deviceID})
		login.DeviceCodeURL = server.URL + "/device"
		login.TokenURL = server.URL + "/token"
		login.RevokeURL = server.URL + "/revoke"
		login.ValidateURL = server.URL + "/validate"

		return login
	})
	t.Cleanup(func() {
		service.SetLoginClientFactory(nil)
	})

	started := client.PostJSON("/api/login/device", map[string]any{}).AssertOK()
	started.AssertJSONPath("status", "pending")
	started.AssertJSONPath("user_code", "ABCD1234")
	started.AssertJSONPath("verification_uri", "https://www.twitch.tv/activate")

	// The flow polls once per interval; the fake Twitch grants at once.
	deadline := time.Now().Add(5 * time.Second)
	for {
		state := client.Get("/api/login/device").AssertOK().JSON[map[string]any]()
		if state["status"] == "done" {
			if state["login"] != "tester" {
				t.Fatalf("login = %v, want tester", state["login"])
			}

			break
		}

		if time.Now().After(deadline) {
			t.Fatal("the device login never finished")
		}

		time.Sleep(100 * time.Millisecond)
	}

	if !service.JarInfo(client.Context(), id).Exists {
		t.Fatal("the flow did not store the cookie jar")
	}

	if got := service.Snapshot(client.Context(), id).Login; got != "tester" {
		t.Fatalf("login = %q, want tester", got)
	}

	// A second start begins a fresh flow, which the interface can cancel.
	client.PostJSON("/api/login/device", map[string]any{}).AssertOK().AssertJSONPath("status", "pending")
	client.Delete("/api/login/device").AssertOK().AssertJSONPath("status", "idle")

	// Signing out revokes the token and removes the jar row.
	client.PostJSON("/api/logout", map[string]any{}).AssertOK().AssertJSONPath("ok", true)

	if service.JarInfo(client.Context(), id).Exists {
		t.Fatal("the cookie jar survived the logout")
	}

	if got := service.Snapshot(client.Context(), id).State; got != miner.StateLoggedOut {
		t.Fatalf("state = %q, want %q", got, miner.StateLoggedOut)
	}
}
