package miner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestParseTokenAcceptsWhatASignInLeaves checks the two shapes the sign-in
// field takes: the token itself, and the address Twitch redirects to.
func TestParseTokenAcceptsWhatASignInLeaves(t *testing.T) {
	t.Parallel()

	const token = "d5k3rdrlqb4daftv8vo9d31ovustfk"

	for _, raw := range []string{
		token,
		"  " + token + "\n",
		"https://www.twitch.tv/#access_token=" + token + "&scope=chat%3Aread&state=abc",
	} {
		got, err := ParseToken(raw)
		if err != nil {
			t.Fatalf("ParseToken(%q) error = %v", raw, err)
		}

		if got != token {
			t.Fatalf("ParseToken(%q) = %q, want the token", raw, got)
		}
	}
}

func TestParseTokenRefusesWhatIsNotAToken(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{
		"",
		"not-a-token",
		"https://example.com/#access_token=short",
		// Another tool's cookie jar is no longer a way in.
		`{"www.twitch.tv|": {"auth-token": {"value": "super-secret-token"}}}`,
	} {
		if _, err := ParseToken(raw); err == nil {
			t.Fatalf("ParseToken(%q) accepted something that is not a token", raw)
		}
	}
}

func TestParseInventoryMergesProgressAndDetails(t *testing.T) {
	t.Parallel()

	campaigns, err := ParseInventoryResponses(
		fixtureMap(t, "inventory.json"),
		fixtureMap(t, "campaigns.json"),
		[]map[string]any{fixtureMap(t, "details.json")},
	)
	if err != nil {
		t.Fatalf("ParseInventoryResponses() error = %v", err)
	}

	var campaign Campaign

	for _, candidate := range campaigns {
		if candidate.ID == "694ea622-d01a-4fce-9a03-527662299f6d" {
			campaign = candidate
		}
	}

	if campaign.ID == "" {
		t.Fatalf("campaign 694ea622 is missing from %d parsed campaigns", len(campaigns))
	}
	if campaign.ID != "694ea622-d01a-4fce-9a03-527662299f6d" {
		t.Fatalf("campaign ID = %q", campaign.ID)
	}

	if campaign.Game.Name != "Overwatch" || campaign.Game.Slug != "overwatch-2" {
		t.Fatalf("game = %+v", campaign.Game)
	}

	if !campaign.Linked {
		t.Fatal("campaign should be linked")
	}

	if len(campaign.Drops) != 10 {
		t.Fatalf("got %d drops, want 10", len(campaign.Drops))
	}

	// The drops of a campaign are listed by the minutes they need, so a position
	// says nothing about which drop the merge left in it. The two halves are read
	// by drop ID: the details answer names the drop and the inventory edge carries
	// the progress of the same ID.
	if got := campaign.Drops[0].RequiredMinutes; got != 30 {
		t.Fatalf("first drop needs %d minutes, want the fewest", got)
	}

	byID := map[string]Drop{}
	for _, drop := range campaign.Drops {
		byID[drop.ID] = drop
	}

	first := byID["0501edab-ec50-11f1-b96e-0a58a9feac02"]
	if first.Name != "OWCS Home Shion Skin" || first.RequiredMinutes != 120 {
		t.Fatalf("drop = %+v, want the details name", first)
	}

	if !first.Claimed {
		t.Fatal("drop should be claimed")
	}

	unclaimed := byID["254e6820-ec50-11f1-96a5-0a58a9feac02"]
	if unclaimed.Name != "Esports Loot Box" || unclaimed.CurrentMinutes == 0 || unclaimed.Claimed {
		t.Fatalf("unclaimed drop = %+v", unclaimed)
	}

	if campaign.Progress() <= 0 || campaign.Progress() >= 1 {
		t.Fatalf("campaign progress = %v, want between 0 and 1", campaign.Progress())
	}
}

func TestCampaignWithoutOwnGameIsDropped(t *testing.T) {
	t.Parallel()

	campaigns, err := ParseInventoryResponses(
		map[string]any{},
		map[string]any{"currentUser": map[string]any{"dropCampaigns": []any{
			map[string]any{"id": "no-game", "status": "ACTIVE", "startAt": "2026-01-01T00:00:00Z", "endAt": "2026-02-01T00:00:00Z"},
		}}},
		nil,
	)
	if err != nil {
		t.Fatalf("ParseInventoryResponses() error = %v", err)
	}

	if len(campaigns) != 0 {
		t.Fatalf("got %d campaigns, want 0", len(campaigns))
	}
}

func TestMergeMapsKeepsProgressValues(t *testing.T) {
	t.Parallel()

	progress := map[string]any{"drop": map[string]any{"self": map[string]any{"currentMinutesWatched": float64(42)}}}
	details := map[string]any{"drop": map[string]any{
		"self":                   map[string]any{"currentMinutesWatched": float64(0)},
		"requiredMinutesWatched": float64(60),
	}}

	merged := mergeMaps(progress, details)

	drop := merged["drop"].(map[string]any)
	self := drop["self"].(map[string]any)
	if self["currentMinutesWatched"] != float64(42) {
		t.Fatalf("progress from the inventory was overwritten: %v", self["currentMinutesWatched"])
	}

	if drop["requiredMinutesWatched"] != float64(60) {
		t.Fatalf("detail value is missing: %v", drop["requiredMinutesWatched"])
	}
}

func TestValidateRejectsForeignClientID(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "OAuth token" {
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		_, _ = w.Write([]byte(`{"user_id": "1", "login": "someone", "client_id": "another-client"}`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.ValidateURL = server.URL

	if _, err := client.Validate(context.Background()); err == nil {
		t.Fatal("Validate() accepted a token of another client")
	}
}

func TestValidateReturnsIdentity(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"user_id": "123456789", "login": "testviewer", "client_id": "` + DefaultClientID + `"}`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.ValidateURL = server.URL

	identity, err := client.Validate(context.Background())
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	if identity.Login != "testviewer" || identity.UserID != "123456789" {
		t.Fatalf("identity = %+v", identity)
	}
}

func TestGQLSendsClientHeaders(t *testing.T) {
	t.Parallel()

	var got http.Header

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		_, _ = w.Write([]byte(`[{"data": {"ok": true}, "extensions": {"operationName": "Inventory"}}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	if _, err := client.GQLOne(context.Background(), opInventory); err != nil {
		t.Fatalf("GQLOne() error = %v", err)
	}

	if got.Get("Client-Id") != DefaultClientID {
		t.Fatalf("Client-Id = %q", got.Get("Client-Id"))
	}

	if got.Get("Authorization") != "OAuth token" {
		t.Fatalf("Authorization = %q", got.Get("Authorization"))
	}

	if !strings.Contains(got.Get("User-Agent"), "tv.twitch.android.app") {
		t.Fatalf("User-Agent = %q", got.Get("User-Agent"))
	}

	if got.Get("Client-Session-Id") == "" || got.Get("X-Device-Id") == "" {
		t.Fatalf("missing client session headers: %v", got)
	}
}

func TestGQLReportsOperationErrors(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"errors": [{"message": "PersistedQueryNotFound"}], "extensions": {"operationName": "Inventory"}}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	_, err := client.GQLOne(context.Background(), opInventory)
	if err == nil || !strings.Contains(err.Error(), "PersistedQueryNotFound") {
		t.Fatalf("GQLOne() error = %v", err)
	}
}

func fixtureMap(t *testing.T, name string) map[string]any {
	t.Helper()

	raw, err := fixtures.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}

	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode fixture %s: %v", name, err)
	}

	return out
}

func TestConnectionQualityScalesTheClientTimeouts(t *testing.T) {
	t.Parallel()

	tests := map[int]time.Duration{
		0:  10 * time.Second, // clamped to 1
		1:  10 * time.Second,
		3:  30 * time.Second,
		6:  60 * time.Second,
		99: 60 * time.Second, // clamped to 6
	}

	for quality, want := range tests {
		client := NewClient("token", ClientOptions{ConnectionQuality: quality})
		if client.http.Timeout != want {
			t.Fatalf("quality %d: timeout = %s, want %s", quality, client.http.Timeout, want)
		}
	}
}

func TestGQLPartialKeepsTheOperationsThatSucceeded(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[
			{"data": {"game": {"id": "1"}}, "extensions": {"operationName": "DirectoryPage_Game"}},
			{"errors": [{"message": "campaign not found"}], "extensions": {"operationName": "DropCampaignDetails"}}
		]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	data, failures, err := client.GQLPartial(context.Background(),
		persistedQuery("DirectoryPage_Game", "hash", map[string]any{}),
		persistedQuery("DropCampaignDetails", "hash", map[string]any{}),
	)
	if err != nil {
		t.Fatalf("GQLPartial() error = %v", err)
	}

	if len(data) != 1 {
		t.Fatalf("data = %v, want the successful response only", data)
	}

	if len(failures) != 1 || failures[0].Operation != "DropCampaignDetails" {
		t.Fatalf("failures = %v, want the refused campaign", failures)
	}

	// The strict path still refuses the whole batch.
	if _, err := client.GQL(context.Background(), persistedQuery("DropCampaignDetails", "hash", map[string]any{})); err == nil {
		t.Fatal("GQL() error = nil, want the operation error")
	}
}

func TestClaimDropReadsTwitchStatuses(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		response string
		want     bool
	}{
		"claimed now":       {`[{"data": {"claimDropRewards": {"status": "ELIGIBLE_FOR_ALL"}}}]`, true},
		"already claimed":   {`[{"data": {"claimDropRewards": {"status": "DROP_INSTANCE_ALREADY_CLAIMED"}}}]`, true},
		"not eligible":      {`[{"data": {"claimDropRewards": {"status": "INELIGIBLE"}}}]`, false},
		"nothing returned":  {`[{"data": {"claimDropRewards": null}}]`, false},
		"already-claim err": {`[{"errors": [{"message": "DropsPage_ClaimDropRewards: ALREADY_CLAIMED"}]}]`, true},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(test.response))
			}))
			defer server.Close()

			client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
			client.gqlURL = server.URL

			ok, err := client.ClaimDrop(context.Background(), "claim-1")
			if err != nil {
				t.Fatalf("ClaimDrop() error = %v", err)
			}

			if ok != test.want {
				t.Fatalf("ClaimDrop() = %v, want %v", ok, test.want)
			}
		})
	}
}

func TestARejectedTokenStopsInsteadOfRetrying(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	_, err := client.GQL(context.Background(), persistedQuery("Inventory", "hash", map[string]any{}))
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("GQL() error = %v, want ErrUnauthorized", err)
	}

	if calls.Load() != 1 {
		t.Fatalf("requests = %d, want 1 (no retries for a rejected token)", calls.Load())
	}
}

func TestAServiceErrorIsRetriedOnce(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		attempt := calls.Add(1)

		if attempt == 1 {
			_, _ = w.Write([]byte(`[{"errors":[{"message":"service error"}]}]`))

			return
		}

		_, _ = w.Write([]byte(`[{"data":{"currentUser":{"id":"1"}}}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	data, err := client.GQLOne(context.Background(), persistedQuery("Inventory", "hash", map[string]any{}))
	if err != nil {
		t.Fatalf("GQLOne() error = %v", err)
	}

	if data == nil {
		t.Fatal("GQLOne() returned no data")
	}

	if calls.Load() != 2 {
		t.Fatalf("requests = %d, want 2 (one retry)", calls.Load())
	}
}

func TestASecondServiceErrorIsNotRetriedAgain(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`[{"errors":[{"message":"service error"}]}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	if _, err := client.GQLOne(context.Background(), persistedQuery("Inventory", "hash", map[string]any{})); err == nil {
		t.Fatal("GQLOne() error = nil, want the service error")
	}

	if calls.Load() != 2 {
		t.Fatalf("requests = %d, want 2 (one retry, then give up)", calls.Load())
	}
}

func TestATransientGQLErrorIsRetriedOnTheNextAttempt(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			_, _ = w.Write([]byte(`[{"errors":[{"message":"service timeout"}]}]`))

			return
		}

		_, _ = w.Write([]byte(`[{"data":{"currentUser":{"id":"1"}}}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	data, err := client.GQLOne(context.Background(), persistedQuery("Inventory", "hash", map[string]any{}))
	if err != nil {
		t.Fatalf("GQLOne() error = %v", err)
	}

	if data == nil || data["currentUser"] == nil {
		t.Fatal("GQLOne() returned no data")
	}

	if calls.Load() != 2 {
		t.Fatalf("requests = %d, want 2", calls.Load())
	}
}

func TestAServerErrorKeepsThePartialData(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"data": {"user": {"id": "1", "dropCampaign": {"id": "c"}}},` +
			`"errors": [{"message": "server error", "path": ["user", "dropCampaign"]}]}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	data, err := client.GQLOne(context.Background(), persistedQuery("CampaignDetails", "hash", map[string]any{}))
	if err != nil {
		t.Fatalf("GQLOne() error = %v", err)
	}

	user, ok := data["user"].(map[string]any)
	if !ok || user["id"] != "1" {
		t.Fatalf("data = %v, want the user fields around the error", data)
	}

	if user["dropCampaign"] != nil {
		t.Fatalf("dropCampaign = %v, want nil at the error path", user["dropCampaign"])
	}
}

// loginPattern reads the logins out of a batched stream info request.
var loginPattern = regexp.MustCompile(`"channel":"([^"]+)"`)

func TestAvailableDropsManyReadsEachChannelByItsOwnID(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		body, _ := io.ReadAll(r.Body)

		if !strings.Contains(string(body), "DropsHighlightService_AvailableDrops") {
			t.Errorf("unexpected operation: %s", body)
		}

		_, _ = w.Write([]byte(dropsEntries(body, func(channelID string) string {
			if channelID != "42" {
				return dropsPaying(channelID, "")
			}

			return `{"data": {"channel": {"id": "42", "viewerDropCampaigns": [
				{"id": "campaign-1"}, {"id": "campaign-2"}, {"id": ""}
			]}}}`
		})))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	// A channel named twice costs one entry of the batch.
	ids, err := client.AvailableDropsMany(context.Background(), []string{"42", "43", "42"})
	if err != nil {
		t.Fatalf("AvailableDropsMany() error = %v", err)
	}

	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want one batch for both channels", got)
	}

	if got := len(ids["42"]); got != 2 {
		t.Fatalf("campaigns of 42 = %v, want the two named ones", ids["42"])
	}

	if got, ok := ids["43"]; !ok || len(got) != 0 {
		t.Fatalf("campaigns of 43 = %v (present %v), want an empty answer", got, ok)
	}
}

func TestAvailableDropsManyLeavesOutAChannelTwitchRefuses(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		_, _ = w.Write([]byte(dropsEntries(body, func(channelID string) string {
			if channelID == "43" {
				return `{"errors": [{"message": "invalid channel id"}]}`
			}

			return dropsPaying(channelID, "campaign-1")
		})))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	ids, err := client.AvailableDropsMany(context.Background(), []string{"42", "43"})
	if err != nil {
		t.Fatalf("AvailableDropsMany() error = %v, want the refused channel kept out of the map", err)
	}

	if _, ok := ids["43"]; ok {
		t.Fatal("a refused channel is in the map, want it left to the caller")
	}

	if len(ids["42"]) != 1 {
		t.Fatalf("campaigns of 42 = %v, want the one it pays out", ids["42"])
	}
}

func TestStreamsManyKeysEachChannelByItsLogin(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)

		body, _ := io.ReadAll(r.Body)
		entries := make([]string, 0, 2)

		for _, login := range loginPattern.FindAllStringSubmatch(string(body), -1) {
			if login[1] == "offline" {
				// Twitch answers a channel with no stream with a user and no
				// stream, and an unknown one with a null user.
				entries = append(entries, `{"data": {"user": {"id": "2", "login": "Offline", "displayName": "Offline"}}}`)

				continue
			}

			entries = append(entries, `{"data": {"user": {"id": "1", "login": "Live", "displayName": "Live",
				"stream": {"viewersCount": 7, "game": {"id": "9", "name": "Game", "slug": "game"}}}}}`)
		}

		_, _ = w.Write([]byte("[" + strings.Join(entries, ",") + "]"))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	channels, err := client.StreamsMany(context.Background(), []string{"live", "offline", "LIVE"})
	if err != nil {
		t.Fatalf("StreamsMany() error = %v", err)
	}

	if got := requests.Load(); got != 1 {
		t.Fatalf("requests = %d, want one batch for both logins", got)
	}

	live, ok := channels["live"]
	if !ok || !live.Online || live.Viewers != 7 || live.Game.Slug != "game" {
		t.Fatalf("live = %+v (present %v), want the channel Twitch answered with a stream", live, ok)
	}

	if offline, ok := channels["offline"]; !ok || offline.Online {
		t.Fatalf("offline = %+v (present %v), want the channel without a stream", offline, ok)
	}
}

func TestRevokeTokenAsksTwitchToInvalidateIt(t *testing.T) {
	t.Parallel()

	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient("token-1", ClientOptions{HTTPClient: server.Client()})
	client.RevokeURL = server.URL + "/revoke"

	if err := client.RevokeToken(context.Background()); err != nil {
		t.Fatalf("RevokeToken() error = %v", err)
	}

	if !strings.Contains(string(body), "token=token-1") {
		t.Fatalf("revoke request = %s, want the token in the form", body)
	}
}

// TestValidateAcceptsTheDeviceClient checks the case the sign-in flow creates:
// the device grant mints its token with the mobile web client, while GraphQL
// asks with the Android one. Both are Twitch clients, so both are welcome.
func TestValidateAcceptsTheDeviceClient(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"user_id": "1", "login": "someone", "client_id": "r8s4dac0uhzifbpu9sjdiwzctle17ff"}`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.ValidateURL = server.URL

	identity, err := client.Validate(context.Background())
	if err != nil {
		t.Fatalf("Validate() error = %v", err)
	}

	if identity.Login != "someone" {
		t.Fatalf("Login = %q, want someone", identity.Login)
	}
}

// TestAllowChannelsCarryTheNameWhateverTheQueryCallsIt checks the two shapes
// Twitch answers with. The campaign details query names a channel displayName
// and name; the inventory query names it name and url. A list read from the
// second one used to arrive with every name blank.
func TestAllowChannelsCarryTheNameWhateverTheQueryCallsIt(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"details":   `{"channels": [{"id": "1", "name": "skiesti", "displayName": "Skiesti"}]}`,
		"inventory": `{"channels": [{"id": "1", "name": "skiesti", "url": "https://www.twitch.tv/skiesti"}]}`,
		"login key": `{"channels": [{"id": "1", "login": "skiesti", "displayName": "Skiesti"}]}`,
	}

	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var allow map[string]any
			if err := json.Unmarshal([]byte(raw), &allow); err != nil {
				t.Fatalf("parse fixture: %v", err)
			}

			channels := parseAllowChannels(allow)
			if len(channels) != 1 {
				t.Fatalf("channels = %v, want one", channels)
			}

			if channels[0].Login != "skiesti" {
				t.Fatalf("login = %q, want skiestic", channels[0].Login)
			}

			if channels[0].DisplayName == "" {
				t.Fatal("the channel has no name to show")
			}
		})
	}
}

// TestAllowChannelsSkipWhatCannotBeWatched checks the empty entries the old
// reader produced: a channel with no name cannot be opened, so it is dropped
// instead of sitting in the list as a comma.
func TestAllowChannelsSkipWhatCannotBeWatched(t *testing.T) {
	t.Parallel()

	var allow map[string]any
	if err := json.Unmarshal([]byte(`{"channels": [{"id": "1"}, {"id": "2", "name": "ok"}]}`), &allow); err != nil {
		t.Fatalf("parse fixture: %v", err)
	}

	channels := parseAllowChannels(allow)
	if len(channels) != 1 || channels[0].Login != "ok" {
		t.Fatalf("channels = %+v, want only the named one", channels)
	}
}

// TestCurrentDropReadsTheProgressTwitchReports checks the call every beat makes
// to learn how far the drop has come. The three answers matter: a session with
// a drop, no session at all, and a session whose id is empty. Only the first is
// progress; the other two must not invent a drop id.
func TestCurrentDropReadsTheProgressTwitchReports(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		body    string
		wantID  string
		wantMin int
		wantOK  bool
	}{
		"progress": {
			body:    `[{"data": {"currentUser": {"dropCurrentSession": {"dropID": "drop-1", "currentMinutesWatched": 37}}}}]`,
			wantID:  "drop-1",
			wantMin: 37,
			wantOK:  true,
		},
		"no session": {
			body: `[{"data": {"currentUser": {"dropCurrentSession": null}}}]`,
		},
		"empty id": {
			body: `[{"data": {"currentUser": {"dropCurrentSession": {"dropID": "", "currentMinutesWatched": 12}}}}]`,
		},
		"no user": {
			body: `[{"data": {"currentUser": null}}]`,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()

			client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
			client.gqlURL = server.URL

			id, minutes, ok, err := client.CurrentDrop(context.Background(), "channel-1")
			if err != nil {
				t.Fatalf("CurrentDrop() error = %v", err)
			}

			if id != test.wantID || minutes != test.wantMin || ok != test.wantOK {
				t.Fatalf("CurrentDrop() = %q, %d, %v; want %q, %d, %v",
					id, minutes, ok, test.wantID, test.wantMin, test.wantOK)
			}
		})
	}
}

// TestCurrentDropReportsTheFailure checks that a refusal reaches the caller
// instead of looking like "no progress". A beat that reads silence as zero would
// reset a drop that is minutes from done.
//
// A rejected token is the answer used here: the client returns it at once,
// while a 5xx is retried and would make the test wait for the backoff.
func TestCurrentDropReportsTheFailure(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	if _, _, ok, err := client.CurrentDrop(context.Background(), "channel-1"); err == nil || ok {
		t.Fatalf("CurrentDrop() = ok %v, err %v; want the failure reported", ok, err)
	}
}

// watchServer answers a playback token, a master playlist, a variant playlist
// with the segments given, and a 200 for each segment. It counts the segment
// requests, which is what Twitch reads as watching.
func watchServer(t *testing.T, segments []string) (*httptest.Server, *int32) {
	t.Helper()

	var heads int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/gql"):
			body, _ := io.ReadAll(r.Body)

			// A claim is answered by the same server, so a test can claim a drop
			// and watch the payload that follows on one stream.
			if strings.Contains(string(body), "DropsPage_ClaimDropRewards") {
				_, _ = w.Write([]byte(`[{"data": {"claimDropRewards": {"status": "ELIGIBLE_FOR_ALL"}}}]`))

				return
			}

			_, _ = w.Write([]byte(`[{"data": {"streamPlaybackAccessToken": {"value": "v", "signature": "s"}}}]`))
		case strings.Contains(r.URL.Path, "/master.m3u8"), strings.HasSuffix(r.URL.Path, ".m3u8") && !strings.Contains(r.URL.Path, "/variant"):
			_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=100\n" + server0(r) + "/variant.m3u8\n"))
		case strings.Contains(r.URL.Path, "/variant.m3u8"):
			// The segments name this server, so the beat reaches it instead of
			// the network. A test that dialed a real host would be flaky and
			// slow, and it would prove nothing about the beat.
			lines := make([]string, 0, len(segments))

			for _, segment := range segments {
				lines = append(lines, "http://"+r.Host+"/"+segment)
			}

			_, _ = w.Write([]byte("#EXTM3U\n" + strings.Join(lines, "\n") + "\n"))
		case r.Method == http.MethodHead:
			atomic.AddInt32(&heads, 1)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(server.Close)

	return server, &heads
}

// server0 is the server's own address, for a playlist that names absolute URLs.
func server0(r *http.Request) string {
	return "http://" + r.Host
}

// TestSendWatchAsksForEverySegment checks the beat Twitch counts as watching:
// each segment in the variant playlist gets a request, and a playlist with none
// is a failure instead of a silent success.
func TestSendWatchAsksForEverySegment(t *testing.T) {
	t.Parallel()

	server, heads := watchServer(t, []string{"seg1.ts", "seg2.ts", "seg3.ts"})

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL + "/gql"
	client.usherURL = server.URL + "/hls/"

	if err := client.SendWatch(context.Background(), "channel"); err != nil {
		t.Fatalf("SendWatch() error = %v", err)
	}

	if got := atomic.LoadInt32(heads); got != 3 {
		t.Fatalf("segment requests = %d, want 3", got)
	}
}

// TestSendWatchRefusesAPlaylistWithoutSegments checks the empty case. A beat that
// reports success without asking for anything would mine nothing while the
// interface says it is watching.
func TestSendWatchRefusesAPlaylistWithoutSegments(t *testing.T) {
	t.Parallel()

	server, _ := watchServer(t, nil)

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL + "/gql"
	client.usherURL = server.URL + "/hls/"

	if err := client.SendWatch(context.Background(), "channel"); err == nil {
		t.Fatal("SendWatch() reported success for a playlist with no segments")
	}
}

// TestSendWatchReportsAFailedSegment checks that one refused segment fails the
// beat. Twitch does not count a screen it could not fetch.
func TestSendWatchReportsAFailedSegment(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/gql"):
			_, _ = w.Write([]byte(`[{"data": {"streamPlaybackAccessToken": {"value": "v", "signature": "s"}}}]`))
		case strings.Contains(r.URL.Path, "/variant.m3u8"):
			_, _ = w.Write([]byte("#EXTM3U\nhttp://" + r.Host + "/seg1.ts\n"))
		case strings.Contains(r.URL.Path, "/hls/"):
			_, _ = w.Write([]byte("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=100\n" + "http://" + r.Host + "/variant.m3u8\n"))
		case r.Method == http.MethodHead:
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL + "/gql"
	client.usherURL = server.URL + "/hls/"

	if err := client.SendWatch(context.Background(), "channel"); err == nil {
		t.Fatal("SendWatch() reported success while a segment was refused")
	}
}

// TestClaimedDropsCountsWhatIsAlreadyMine checks the count the inventory page
// shows. A drop counts once it is claimed. A drop Twitch lists with no minutes
// to watch and an id also counts, which is how a grant of a zero-minute reward
// arrives: the drop is done the moment it exists. A drop without an id is not a
// drop yet, and an unclaimed one still owes minutes.
func TestClaimedDropsCountsWhatIsAlreadyMine(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		drops []Drop
		want  int
	}{
		"claimed":            {[]Drop{{ID: "a", RequiredMinutes: 60, CurrentMinutes: 60, Claimed: true}}, 1},
		"granted at zero":    {[]Drop{{ID: "a", RequiredMinutes: 0}}, 1},
		"minutes still owed": {[]Drop{{ID: "a", RequiredMinutes: 60, CurrentMinutes: 30}}, 0},
		"no id":              {[]Drop{{ID: "", RequiredMinutes: 0}}, 0},
		"nothing":            {nil, 0},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got := (Campaign{Drops: test.drops}).ClaimedDrops(); got != test.want {
				t.Fatalf("ClaimedDrops() = %d, want %d", got, test.want)
			}
		})
	}
}

// TestFetchInventoryReadsThreeCallsIntoOneInventory checks the refresh: the
// inventory call, the dashboard call, and one detail call for each campaign that
// can still be earned. A detail Twitch refuses is recorded as skipped rather
// than failing the whole refresh.
func TestFetchInventoryReadsThreeCallsIntoOneInventory(t *testing.T) {
	t.Parallel()

	refused := 0

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		text := string(body)

		switch {
		case strings.Contains(text, "Inventory"):
			_, _ = w.Write([]byte(`[{"data": {"currentUser": {"inventory": {"dropCampaignsInProgress": []}}}}]`))
		case strings.Contains(text, "ViewerDropsDashboard"):
			_, _ = w.Write([]byte(`[{"data": {"currentUser": {"dropCampaigns": [
				{"id": "keep", "name": "Keep", "status": "ACTIVE", "startAt": "2026-01-01T00:00:00Z", "endAt": "2027-01-01T00:00:00Z", "game": {"id": "1", "name": "Game"}},
				{"id": "refused", "name": "Refused", "status": "ACTIVE", "startAt": "2026-01-01T00:00:00Z", "endAt": "2027-01-01T00:00:00Z", "game": {"id": "1", "name": "Game"}}
			]}}}]`))
		case strings.Contains(text, "DropCampaignDetails"):
			if strings.Contains(text, "refused") {
				refused++

				// A refused detail is a GraphQL error inside a 200, not a
				// rejected token: a 401 ends the sign-in, not the campaign.
				_, _ = w.Write([]byte(`[{"errors": [{"message": "campaign not found"}],
					"extensions": {"operationName": "DropCampaignDetails"}}]`))

				return
			}

			_, _ = w.Write([]byte(`[{"data": {"user": {"dropCampaign": {
				"id": "keep", "name": "Keep", "status": "ACTIVE",
				"startAt": "2026-01-01T00:00:00Z", "endAt": "2027-01-01T00:00:00Z",
				"game": {"id": "1", "name": "Game"},
				"drops": [{"id": "d1", "name": "Drop", "requiredMinutesWatched": 30}]
			}}}}]`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	inventory, err := client.FetchInventory(context.Background())
	if err != nil {
		t.Fatalf("FetchInventory() error = %v, a refused detail must not fail the refresh", err)
	}

	if len(inventory.Campaigns) == 0 {
		t.Fatal("FetchInventory() returned no campaign")
	}

	if inventory.SkippedDetails != 1 {
		t.Fatalf("SkippedDetails = %d, want 1", inventory.SkippedDetails)
	}

	if refused == 0 {
		t.Fatal("the refused detail was never asked for")
	}
}

// TestTheInventoryAsksForDetailsSeveralAtATime pins the other half of a
// refresh's cost. The detail batches of one inventory used to travel one after
// another, ten campaigns each, so the 159 campaigns of a real account cost
// sixteen round trips in a row; they now carry twenty campaigns each and several
// travel at once. The batches are joined in the order they were cut, never in
// the order their answers arrive, so one inventory names its campaigns in the
// same order in every run.
func TestTheInventoryAsksForDetailsSeveralAtATime(t *testing.T) {
	t.Parallel()

	const campaigns = 45

	var (
		mu       sync.Mutex
		inFlight int
		peak     int
		batches  []int
	)

	// One campaign each minute, so the campaign order the inventory ends with
	// is decided by the batches and not by a tie the sort may settle either way.
	endsAt := func(index int) string {
		return time.Date(2027, 1, 1, 0, index, 0, 0, time.UTC).Format(time.RFC3339)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		text := string(body)

		switch {
		case strings.Contains(text, "Inventory"):
			_, _ = w.Write([]byte(`[{"data": {"currentUser": {"inventory": {"dropCampaignsInProgress": []}}}}]`))

		case strings.Contains(text, "ViewerDropsDashboard"):
			shells := make([]string, 0, campaigns)
			for index := range campaigns {
				shells = append(shells, fmt.Sprintf(
					`{"id": "c%02d", "name": "Campaign %02d", "status": "ACTIVE", "startAt": "2026-01-01T00:00:00Z", "endAt": %q, "game": {"id": "1", "name": "Game"}}`,
					index, index, endsAt(index)))
			}

			_, _ = w.Write([]byte(`[{"data": {"currentUser": {"dropCampaigns": [` + strings.Join(shells, ",") + `]}}}]`))

		case strings.Contains(text, "DropCampaignDetails"):
			mu.Lock()
			inFlight++
			peak = max(peak, inFlight)
			mu.Unlock()

			defer func() {
				mu.Lock()
				inFlight--
				mu.Unlock()
			}()

			var ops []map[string]any
			if err := json.Unmarshal(body, &ops); err != nil {
				t.Errorf("detail request is not a batch of operations: %v", err)
			}

			mu.Lock()
			batches = append(batches, len(ops))
			mu.Unlock()

			// A real detail call takes about half a second. The wait is what
			// lets two of them be in flight at once.
			time.Sleep(50 * time.Millisecond)

			answers := make([]string, 0, len(ops))
			for _, op := range ops {
				variables, _ := op["variables"].(map[string]any)
				id := stringOr(variables["dropID"])

				answers = append(answers, fmt.Sprintf(
					`{"data": {"user": {"dropCampaign": {"id": %q, "name": "Campaign", "status": "ACTIVE", "startAt": "2026-01-01T00:00:00Z", "endAt": %q, "game": {"id": "1", "name": "Game"}, "drops": [{"id": %q, "name": "Drop", "requiredMinutesWatched": 30}]}}}}`,
					id, endsAt(len(answers)), "d-"+id))
			}

			_, _ = w.Write([]byte("[" + strings.Join(answers, ",") + "]"))

		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL
	// The concurrency is the subject, not the rate: the shipped limiter would
	// spend half a second spacing sixteen campaigns.
	client.limiter = NewLimiter(1000)

	order := func(inventory Inventory) []string {
		ids := make([]string, 0, len(inventory.Campaigns))
		for _, campaign := range inventory.Campaigns {
			ids = append(ids, campaign.ID)
		}

		return ids
	}

	first, err := client.FetchInventory(context.Background())
	if err != nil {
		t.Fatalf("FetchInventory() error = %v", err)
	}

	mu.Lock()
	firstPeak, firstBatches := peak, append([]int(nil), batches...)
	mu.Unlock()

	// Twenty campaigns per request is what the scan's checks already travel by,
	// so 45 campaigns are three requests and not five. The sizes are read in the
	// order the requests arrived, which is the concurrency's own business, so
	// they are compared sorted.
	slices.Sort(firstBatches)

	if want := []int{5, 20, 20}; !slices.Equal(firstBatches, want) {
		t.Fatalf("detail requests carried %v campaigns, want %v", firstBatches, want)
	}

	if firstPeak < 2 {
		t.Fatalf("peak detail requests in flight = %d, want at least 2: the batches travelled one after another", firstPeak)
	}

	second, err := client.FetchInventory(context.Background())
	if err != nil {
		t.Fatalf("second FetchInventory() error = %v", err)
	}

	if got, want := order(second), order(first); !slices.Equal(got, want) {
		t.Fatalf("second inventory named campaigns %v, want %v: the batches were joined in the order they finished", got, want)
	}

	if got, want := len(order(first)), campaigns; got != want {
		t.Fatalf("inventory holds %d campaigns, want %d", got, want)
	}
}

// TestAZeroMinuteDropIsDoneEverywhere checks the one definition of a finished
// drop. Twitch lists a granted zero-minute reward with no minutes to watch, and
// the count of a campaign's drops already read that as done while the minutes
// left still counted it as work in progress. The inventory showed a campaign
// with "1/2 drops" beside "0m to watch", and every other sum of what is left
// read that drop as owed.
func TestAZeroMinuteDropIsDoneEverywhere(t *testing.T) {
	t.Parallel()

	now := time.Now()

	campaign := Campaign{
		Status:   "ACTIVE",
		StartsAt: now.Add(-time.Hour),
		EndsAt:   now.Add(time.Hour),
		Drops: []Drop{
			{ID: "granted", Name: "Granted", RequiredMinutes: 0, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour)},
			{ID: "owed", Name: "Owed", RequiredMinutes: 30, CurrentMinutes: 0, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour)},
		},
	}

	if got := campaign.ClaimedDrops(); got != 1 {
		t.Fatalf("ClaimedDrops() = %d, want the granted zero-minute drop counted", got)
	}

	if got := campaign.RemainingMinutes(); got != 30 {
		t.Fatalf("RemainingMinutes() = %d, want the 30 minutes of the drop still owed", got)
	}

	// A campaign that holds only done drops owes nothing.
	done := campaign
	done.Drops = campaign.Drops[:1]

	if got := done.RemainingMinutes(); got != 0 {
		t.Fatalf("RemainingMinutes() = %d for a campaign with only done drops, want 0", got)
	}

	if drop := done.NextDrop(now); drop == nil || drop.ID != "granted" {
		t.Fatalf("NextDrop() = %v, want the drop the campaign finished on", drop)
	}
}

// TestNextDropNamesWhatACampaignStandsOn checks the line a page draws for a
// campaign with nothing left to earn: the drop it finished on, or nothing at
// all for a campaign that carries no drops.
func TestNextDropNamesWhatACampaignStandsOn(t *testing.T) {
	t.Parallel()

	now := time.Now()

	early := Drop{ID: "early", Claimed: true, EndsAt: now.Add(-2 * time.Hour)}
	late := Drop{ID: "late", Claimed: true, EndsAt: now.Add(-time.Hour)}

	campaign := Campaign{Drops: []Drop{early, late}}

	if drop := campaign.NextDrop(now); drop == nil || drop.ID != "late" {
		t.Fatalf("NextDrop() = %v, want the drop that finished last", drop)
	}

	if drop := (Campaign{}).NextDrop(now); drop != nil {
		t.Fatalf("NextDrop() = %v for a campaign with no drops, want nil", drop)
	}
}
