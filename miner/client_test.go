package miner

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseAuthTokenAcceptsBothJarLayouts(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"domain and path": `{"www.twitch.tv|": {"auth-token": {"value": "abc", "domain": "www.twitch.tv"}}}`,
		"domain only":     `{"www.twitch.tv": {"auth-token": {"value": "def"}}}`,
		"dot domain":      `{".twitch.tv|": {"auth-token": {"value": "ghi"}}}`,
	}

	want := map[string]string{
		"domain and path": "abc",
		"domain only":     "def",
		"dot domain":      "ghi",
	}

	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			token, err := ParseAuthToken([]byte(raw))
			if err != nil {
				t.Fatalf("ParseAuthToken() error = %v", err)
			}

			if token != want[name] {
				t.Fatalf("ParseAuthToken() = %q, want %q", token, want[name])
			}
		})
	}
}

func TestParseAuthTokenRejectsJarWithoutTwitchCookie(t *testing.T) {
	t.Parallel()

	if _, err := ParseAuthToken([]byte(`{"example.com|": {}}`)); err == nil {
		t.Fatal("ParseAuthToken() accepted a jar without a Twitch cookie")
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

	first := campaign.Drops[0]
	if first.Name != "OWCS Home Shion Skin" || first.RequiredMinutes != 120 {
		t.Fatalf("first drop = %+v", first)
	}

	if !first.Claimed {
		t.Fatal("first drop should be claimed")
	}

	unclaimed := campaign.Drops[2]
	if unclaimed.Name != "Esports Loot Box" || unclaimed.CurrentMinutes == 0 {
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

func TestAvailableDropsReadsTheCampaignList(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)

		if !strings.Contains(string(body), "DropsHighlightService_AvailableDrops") {
			t.Errorf("unexpected operation: %s", body)
		}

		if !strings.Contains(string(body), `"channelID":"42"`) {
			t.Errorf("channelID variable missing: %s", body)
		}

		_, _ = w.Write([]byte(`[{"data": {"channel": {"viewerDropCampaigns": [
			{"id": "campaign-1"}, {"id": "campaign-2"}, {"id": ""}
		]}}}]`))
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.gqlURL = server.URL

	ids, err := client.AvailableDrops(context.Background(), "42")
	if err != nil {
		t.Fatalf("AvailableDrops() error = %v", err)
	}

	if len(ids) != 2 || ids[0] != "campaign-1" || ids[1] != "campaign-2" {
		t.Fatalf("ids = %v, want the two named campaigns", ids)
	}
}

func TestTheDeviceLoginFlowGrantsAToken(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/device"):
			_, _ = w.Write([]byte(`{
				"device_code": "device-1",
				"user_code": "ABCD1234",
				"verification_uri": "https://www.twitch.tv/activate",
				"interval": 5,
				"expires_in": 1800
			}`))
		case strings.HasSuffix(r.URL.Path, "/token"):
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), "grant_type=urn%3Aietf%3Aparams%3Aoauth%3Agrant-type%3Adevice_code") {
				t.Errorf("token request missing the device grant: %s", body)
			}

			_, _ = w.Write([]byte(`{"access_token": "token-1", "token_type": "bearer"}`))
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	client := NewClient("", ClientOptions{HTTPClient: server.Client()})
	client.DeviceCodeURL = server.URL + "/device"
	client.TokenURL = server.URL + "/token"

	code, err := client.RequestDeviceCode(context.Background())
	if err != nil {
		t.Fatalf("RequestDeviceCode() error = %v", err)
	}

	if code.UserCode != "ABCD1234" || code.Interval != 5 {
		t.Fatalf("code = %+v, want the issued one", code)
	}

	poll, err := client.PollDeviceCode(context.Background(), code.DeviceCode, code.Interval)
	if err != nil {
		t.Fatalf("PollDeviceCode() error = %v", err)
	}

	if poll.Token != "token-1" || poll.Pending {
		t.Fatalf("poll = %+v, want the granted token", poll)
	}
}

func TestADeviceLoginPollReportsPendingAndExpiry(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/expired") {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error": "expired_token"}`))

			return
		}

		// Twitch answers an unconfirmed code with HTTP 400.
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error": "authorization_pending"}`))
	}))
	defer server.Close()

	client := NewClient("", ClientOptions{HTTPClient: server.Client()})
	client.TokenURL = server.URL + "/token"
	expiredURL := server.URL + "/expired"

	poll, err := client.PollDeviceCode(context.Background(), "device-1", 5)
	if err != nil {
		t.Fatalf("PollDeviceCode() error = %v", err)
	}

	if !poll.Pending {
		t.Fatal("an authorization_pending answer must keep the flow waiting")
	}

	expiry := NewClient("", ClientOptions{HTTPClient: server.Client()})
	expiry.TokenURL = expiredURL

	if _, err := expiry.PollDeviceCode(context.Background(), "device-1", 5); !errors.Is(err, ErrDeviceCodeExpired) {
		t.Fatalf("PollDeviceCode() error = %v, want ErrDeviceCodeExpired", err)
	}
}

func TestTheAuthTokenJarCarriesTheToken(t *testing.T) {
	t.Parallel()

	raw := AuthTokenJar("token-1")

	token, err := ParseAuthToken(raw)
	if err != nil {
		t.Fatalf("ParseAuthToken() error = %v", err)
	}

	if token != "token-1" {
		t.Fatalf("token = %q, want token-1", token)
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
