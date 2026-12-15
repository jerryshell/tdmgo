package feature_test

import (
	"strings"
	"testing"

	"app/services"
	"app/tests"
)

func TestTheStatusEndpointReportsTheMinerState(t *testing.T) {
	// A fresh test database stores no token, so the miner starts logged out.
	client := tests.New(t)

	response := client.GetJSON("/api/status").AssertOK()
	response.AssertJSONPath("state", "logged_out")
}

func TestTheSettingsEndpointReturnsDefaults(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/settings").AssertOK().AssertJSON(map[string]string{"priority_mode": "low_availability"})
}

func TestTheStatusPayloadStaysSmallForPolling(t *testing.T) {
	client := tests.New(t)

	// The dashboard polls /api/status every few seconds, so it must not carry
	// the game list; /api/games serves that separately.
	response := client.GetJSON("/api/status").AssertOK()
	if strings.Contains(response.Body, `"games"`) {
		t.Fatalf("status payload carries the game list again: %s", response.Body)
	}
}

func TestTheStatusPayloadCarriesTheQueue(t *testing.T) {
	client := tests.New(t)

	// The dashboard draws the ranking from the status poll. An account with
	// nothing ranked yet answers an empty list, a zero count and no hold
	// reason, never a missing field.
	response := client.GetJSON("/api/status").AssertOK()
	response.AssertJSONPath("queue_total", 0)
	response.AssertJSONPath("hold_reason", "")
	response.AssertJSONCount("queue", 0)
}

func TestDiagnosticsReportsTheEnvironmentWithoutSecrets(t *testing.T) {
	client := tests.New(t)

	// A stored token, pasted through the API against a fake Twitch.
	acceptValidate(t, services.From(client.Context()))
	client.PostJSON("/api/sign-in", map[string]any{"token": testToken}).AssertOK()

	response := client.GetJSON("/api/diagnostics").AssertOK()

	response.AssertJSONPath("sign_in.signed_in", true)

	for _, field := range []string{"build", "miner", "sign_in", "server"} {
		if !strings.Contains(response.Body, `"`+field+`"`) {
			t.Fatalf("diagnostics is missing %q: %s", field, response.Body)
		}
	}

	if strings.Contains(response.Body, testToken) {
		t.Fatalf("diagnostics leaked the token: %s", response.Body)
	}
}
