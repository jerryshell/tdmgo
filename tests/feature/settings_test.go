package feature_test

import (
	"fmt"
	"net/http"
	"reflect"
	"sync"
	"testing"

	"go.laravel.com/db"

	"app/miner"
	"app/services"

	"app/tests"
)

func TestTheSettingsEndpointRejectsAnUnsupportedPriorityMode(t *testing.T) {
	client := tests.New(t)

	client.PutJSON("/api/settings", map[string]any{
		"priority_mode":      "everything",
		"refresh_interval":   60,
		"connection_quality": 1,
		"priority":           []string{},
		"exclude":            []string{},
	}).AssertStatus(http.StatusUnprocessableEntity)
}

func TestTheSettingsEndpointRejectsOutOfRangeValues(t *testing.T) {
	client := tests.New(t)

	cases := map[string]map[string]any{
		"refresh interval below the minimum": {
			"priority_mode":      "ending_soonest",
			"refresh_interval":   5,
			"connection_quality": 1,
		},
		"refresh interval above the maximum": {
			"priority_mode":      "ending_soonest",
			"refresh_interval":   7200,
			"connection_quality": 1,
		},
		"connection quality below the minimum": {
			"priority_mode":      "ending_soonest",
			"refresh_interval":   60,
			"connection_quality": 0,
		},
		"connection quality above the maximum": {
			"priority_mode":      "ending_soonest",
			"refresh_interval":   60,
			"connection_quality": 7,
		},
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			client.PutJSON("/api/settings", body).AssertStatus(http.StatusUnprocessableEntity)
		})
	}
}

func TestTheSettingsEndpointStoresAValidUpdate(t *testing.T) {
	client := tests.New(t)

	client.PutJSON("/api/settings", map[string]any{
		"priority_mode":      "ending_soonest",
		"priority_only":      true,
		"refresh_interval":   120,
		"connection_quality": 4,
		"priority":           []string{"Overwatch"},
		"exclude":            []string{"Fortnite"},
	}).AssertOK().AssertJSONPath("priority_mode", "ending_soonest").AssertJSONPath("priority_only", true)

	client.GetJSON("/api/settings").AssertOK().AssertJSON(map[string]any{
		"priority_mode": "ending_soonest",
		"priority_only": true,
	})
}

// TestAnOlderPriorityOnlyValueKeepsItsScope checks the value an older version
// stored. It named the scope and the strategy in one field, so it is read as
// the scope it meant, with the strategy the interface showed beside it: a
// person who upgraded keeps mining only their priority games.
func TestAnOlderPriorityOnlyValueKeepsItsScope(t *testing.T) {
	client := tests.New(t)

	client.PutJSON("/api/settings", map[string]any{
		"priority_mode": "priority_only",
		"priority":      []string{"Overwatch"},
	}).AssertOK()

	client.GetJSON("/api/settings").AssertOK().AssertJSON(map[string]any{
		"priority_only": true,
		"priority_mode": "low_availability",
	})
}

// TestAPartialSettingsBodyKeepsTheOtherFields checks that a request naming one
// setting changes only that setting: the rest stay as the account had them.
func TestAPartialSettingsBodyKeepsTheOtherFields(t *testing.T) {
	client := tests.New(t)

	client.PutJSON("/api/settings", map[string]any{
		"priority_mode":         "ending_soonest",
		"language":              "zh-CN",
		"proxy":                 "http://127.0.0.1:7890",
		"refresh_interval":      120,
		"connection_quality":    3,
		"enable_badges_emotes":  true,
		"available_drops_check": true,
		"priority":              []string{"Fortnite"},
		"exclude":               []string{"Chess"},
	}).AssertOK()

	client.PutJSON("/api/settings", map[string]any{"refresh_interval": 30}).AssertOK().
		AssertJSONPath("refresh_interval", float64(30))

	response := client.GetJSON("/api/settings").AssertOK()

	for path, want := range map[string]any{
		"refresh_interval":      float64(30),
		"priority_mode":         "ending_soonest",
		"language":              "zh-CN",
		"proxy":                 "http://127.0.0.1:7890",
		"connection_quality":    float64(3),
		"enable_badges_emotes":  true,
		"available_drops_check": true,
	} {
		response.AssertJSONPath(path, want)
	}
}

// TestTwoPartialSettingsSavesLoseNoField guards the merge a partial body gets.
// A save names one field and the app writes every field back, so a save that
// read the settings before another one wrote carries the other one's stale
// copy: whichever field it did not name reverts. The interface reaches this on
// its own, because every page saves the language it was switched to, so a
// settings slider saved at that moment used to lose the language.
//
// The two saves run through the service rather than two requests: a feature
// test wraps its database in one transaction, and concurrent requests on it
// fight over that transaction's savepoints rather than testing the app. A
// goroutine of the test's own takes db.Concurrent for it, as the framework asks.
func TestTwoPartialSettingsSavesLoseNoField(t *testing.T) {
	client := tests.New(t)
	service := services.From(client.Context()).Miner
	account := defaultAccountID(t, client)

	for round := range 15 {
		priority := fmt.Sprintf("Game %d", round)
		exclude := fmt.Sprintf("Excluded %d", round)

		var wg sync.WaitGroup

		wg.Add(2)

		go func() {
			defer wg.Done()

			_, err := service.PatchSettings(db.Concurrent(client.Context()), account, func(settings *miner.Settings) {
				settings.Priority = []string{priority}
			})
			if err != nil {
				t.Errorf("round %d: PatchSettings(priority) error = %v", round, err)
			}
		}()

		go func() {
			defer wg.Done()

			_, err := service.PatchSettings(db.Concurrent(client.Context()), account, func(settings *miner.Settings) {
				settings.Exclude = []string{exclude}
			})
			if err != nil {
				t.Errorf("round %d: PatchSettings(exclude) error = %v", round, err)
			}
		}()

		wg.Wait()

		stored, err := service.Settings(client.Context(), account)
		if err != nil {
			t.Fatalf("round %d: Settings() error = %v", round, err)
		}

		if !reflect.DeepEqual(stored.Priority, []string{priority}) {
			t.Fatalf("round %d: priority = %v, want [%s]: the save that wrote it was reverted", round, stored.Priority, priority)
		}

		if !reflect.DeepEqual(stored.Exclude, []string{exclude}) {
			t.Fatalf("round %d: exclude = %v, want [%s]: the save that wrote it was reverted", round, stored.Exclude, exclude)
		}
	}
}

// settingsProfileA and settingsProfileB are two complete settings values that
// differ in a shared field and a per-account field. A read beside a full save
// must show one whole profile and never a mix of both.
func settingsProfileA() miner.Settings {
	profile := miner.DefaultSettings()
	profile.PriorityMode = miner.PriorityEndingSoonest
	profile.PriorityOnly = false
	profile.Priority = []string{"Game A"}
	profile.Exclude = []string{"Game X"}
	profile.EnableBadgesEmotes = false
	profile.AvailableDropsCheck = false
	profile.ConnectionQuality = 2
	profile.RefreshInterval = 30
	profile.Proxy = "http://127.0.0.1:1111"
	profile.Language = "en"

	return profile.Normalize()
}

func settingsProfileB() miner.Settings {
	profile := miner.DefaultSettings()
	profile.PriorityMode = miner.PriorityLowAvailability
	profile.PriorityOnly = true
	profile.Priority = []string{"Game B", "Game C"}
	profile.Exclude = []string{"Game Y"}
	profile.EnableBadgesEmotes = true
	profile.AvailableDropsCheck = true
	profile.ConnectionQuality = 5
	profile.RefreshInterval = 240
	profile.Proxy = "socks5://127.0.0.1:2222"
	profile.Language = "zh-CN"

	return profile.Normalize()
}

// TestAReadDuringASettingsSaveSeesOneWholeProfile guards the write lock around
// every settings row: without it a save writes its rows one at a time, and a
// read beside it saw the old shared row and the new account row in one answer.
func TestAReadDuringASettingsSaveSeesOneWholeProfile(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	profileA := settingsProfileA()
	profileB := settingsProfileB()

	for round := range 40 {
		if err := service.UpdateSettings(ctx, id, profileA); err != nil {
			t.Fatalf("round %d: UpdateSettings() error = %v", round, err)
		}

		gate := make(chan struct{})
		var wg sync.WaitGroup

		wg.Add(2)

		var (
			writeErr error
			readErr  error
			got      miner.Settings
		)

		go func() {
			defer wg.Done()
			<-gate
			_, writeErr = service.PatchSettings(db.Concurrent(ctx), id, func(settings *miner.Settings) {
				*settings = profileB
			})
		}()

		go func() {
			defer wg.Done()
			<-gate
			got, readErr = service.Settings(db.Concurrent(ctx), id)
		}()

		close(gate)
		wg.Wait()

		if writeErr != nil {
			t.Fatalf("round %d: PatchSettings() error = %v", round, writeErr)
		}

		if readErr != nil {
			t.Fatalf("round %d: Settings() error = %v", round, readErr)
		}

		if !reflect.DeepEqual(got, profileA) && !reflect.DeepEqual(got, profileB) {
			t.Fatalf("round %d: read mixed two settings profiles: %+v", round, got)
		}
	}
}
