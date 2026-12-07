package feature_test

import (
	"net/http"
	"testing"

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
		"priority_mode":      "priority_only",
		"refresh_interval":   120,
		"connection_quality": 4,
		"priority":           []string{"Overwatch"},
		"exclude":            []string{"Fortnite"},
	}).AssertOK().AssertJSONPath("priority_mode", "priority_only")

	client.GetJSON("/api/settings").AssertOK().AssertJSON(map[string]string{
		"priority_mode": "priority_only",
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
