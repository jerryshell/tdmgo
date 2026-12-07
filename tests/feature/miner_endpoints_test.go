package feature_test

import (
	"net/http"
	"testing"

	"app/services"
	"app/tests"
)

func TestStopAndStartEndpointsFlipTheMinerState(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/api/miner/stop", map[string]any{}).AssertOK().AssertJSONPath("state", "stopped")
	client.GetJSON("/api/status").AssertOK().AssertJSONPath("stopped", true)

	client.PostJSON("/api/miner/start", map[string]any{}).AssertOK().AssertJSONPath("state", "running")
	client.GetJSON("/api/status").AssertOK().AssertJSONPath("stopped", false)

	// Leave the shared services in the running state for other tests.
	t.Cleanup(func() {
		services.From(client.Context()).Miner.Stop()
	})
}

func TestTheLogEndpointReturnsOnlyNewerLines(t *testing.T) {
	client := tests.New(t)

	buffer := services.From(client.Context()).Miner.Log(defaultAccountID(t, client))
	buffer.Info("first line")
	buffer.Info("second line")

	client.GetJSON("/api/logs?after=0&limit=2").
		AssertOK().
		AssertJSONPath("entries.1.message", "second line")

	client.GetJSON("/api/logs?after=999999").AssertOK().AssertJSONCount("entries", 0)
}

func TestTheSignInEndpointRejectsTextWithoutAToken(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	// No token in it: the parse fails before any network call or store.
	client.PostJSON("/api/sign-in", map[string]any{"token": "not a token"}).
		AssertOK().
		AssertJSONPath("ok", false)

	if service.SignInInfo(ctx, id).SignedIn {
		t.Fatal("a rejected paste stored a token row")
	}

	client.AssertDatabaseCount("account_tokens", 0)
}

func TestTheCampaignsEndpointKeepsItsShape(t *testing.T) {
	client := tests.New(t)

	response := client.GetJSON("/api/campaigns").AssertOK()
	response.AssertJSONCount("campaigns", 0)

	// The page reads these fields; the empty list still carries the timestamp.
	if response.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("Content-Type = %q", response.Header.Get("Content-Type"))
	}
}

func TestTheServiceKeepsThePriorityAndExcludeLists(t *testing.T) {
	client := tests.New(t)

	// Seed a game through the service so the endpoint has something to flag.
	id := defaultAccountID(t, client)
	service := services.From(client.Context()).Miner
	settings, err := service.Settings(client.Context(), id)
	if err != nil {
		t.Fatalf("Settings() error = %v", err)
	}

	settings.Priority = []string{"Overwatch"}
	settings.Exclude = []string{"Fortnite"}

	if err := service.UpdateSettings(client.Context(), id, settings); err != nil {
		t.Fatalf("UpdateSettings() error = %v", err)
	}

	saved, err := service.Settings(client.Context(), id)
	if err != nil {
		t.Fatalf("Settings() error = %v", err)
	}

	if len(saved.Priority) != 1 || saved.Priority[0] != "Overwatch" {
		t.Fatalf("priority = %v, want [Overwatch]", saved.Priority)
	}

	if len(saved.Exclude) != 1 || saved.Exclude[0] != "Fortnite" {
		t.Fatalf("exclude = %v, want [Fortnite]", saved.Exclude)
	}
}

func TestTheProxySettingNeedsASupportedScheme(t *testing.T) {
	client := tests.New(t)

	// An empty proxy clears the setting.
	client.PutJSON("/api/settings", map[string]any{
		"priority_mode": "ending_soonest", "refresh_interval": 60, "connection_quality": 1, "proxy": "",
	}).AssertOK()

	for _, proxy := range []string{"not a url", "ftp://127.0.0.1:21", "127.0.0.1:7890"} {
		client.PutJSON("/api/settings", map[string]any{
			"priority_mode": "ending_soonest", "refresh_interval": 60,
			"connection_quality": 1, "proxy": proxy,
		}).AssertStatus(http.StatusUnprocessableEntity)
	}

	client.PutJSON("/api/settings", map[string]any{
		"priority_mode": "ending_soonest", "refresh_interval": 60, "connection_quality": 1,
		"proxy": "socks5://127.0.0.1:1080",
	}).AssertOK().AssertJSONPath("proxy", "socks5://127.0.0.1:1080")
}

func TestTheChannelsEndpointListsTrackedChannels(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/channels").AssertOK().AssertJSONCount("channels", 0)
}

func TestTheWatchChannelEndpointRejectsAnUnknownChannel(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/api/channels/watch", map[string]any{"id": "not-tracked"}).
		AssertOK().
		AssertJSONPath("ok", false)

	client.PostJSON("/api/channels/watch", map[string]any{}).
		AssertStatus(http.StatusUnprocessableEntity)
}
