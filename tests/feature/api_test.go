package feature_test

import (
	"strings"
	"testing"

	"app/services"
	"app/tests"
)

func TestTheStatusEndpointReportsTheMinerState(t *testing.T) {
	// A fresh test database stores no jar, so the miner starts logged out.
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

func TestDiagnosticsReportsTheEnvironmentWithoutSecrets(t *testing.T) {
	client := tests.New(t)

	// A stored jar, pasted through the API against a fake Twitch.
	acceptValidate(t, services.From(client.Context()))
	client.PostJSON("/api/cookies", map[string]any{"cookie": validJar}).AssertOK()

	response := client.GetJSON("/api/diagnostics").AssertOK()

	response.AssertJSONPath("cookie.exists", true)
	response.AssertJSONPath("cookie.bytes", len(validJar))

	for _, field := range []string{"build", "miner", "cookie", "server"} {
		if !strings.Contains(response.Body, `"`+field+`"`) {
			t.Fatalf("diagnostics is missing %q: %s", field, response.Body)
		}
	}

	if strings.Contains(response.Body, "super-secret-token") {
		t.Fatalf("diagnostics leaked the token: %s", response.Body)
	}
}
