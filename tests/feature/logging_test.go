package feature_test

import (
	"strings"
	"testing"

	"app/internal/minerapp"
	"app/services"
	"app/tests"
)

// systemLines joins the system stream, so tests can assert on it.
func systemLines(t *testing.T, service *minerapp.Service) string {
	t.Helper()

	entries := service.SystemLog().Entries(0, 0)
	lines := make([]string, 0, len(entries))
	for _, entry := range entries {
		lines = append(lines, entry.Message)
	}

	return strings.Join(lines, "\n")
}

// accountLines joins the account's stream, so tests can assert on it.
func accountLines(t *testing.T, service *minerapp.Service, id int64) string {
	t.Helper()

	entries := service.Log(id).Entries(0, 0)
	lines := make([]string, 0, len(entries))
	for _, entry := range entries {
		lines = append(lines, entry.Message)
	}

	return strings.Join(lines, "\n")
}

// TestFailedRequestsLandInTheSystemLog checks the iron rule that no HTTP
// failure stays silent: the endpoint and the status appear in the system
// stream, where a bug report can find them.
func TestFailedRequestsLandInTheSystemLog(t *testing.T) {
	client := tests.New(t)
	service := services.From(client.Context()).Miner

	client.DeleteJSON("/api/accounts/999").AssertNotFound()

	if lines := systemLines(t, service); !strings.Contains(lines, "DELETE /api/accounts/999 -> 404") {
		t.Fatalf("system log = %q, want the failed request", lines)
	}
}

// TestABadPasteWarnsInTheAccountLogWithoutTheToken checks that a refused
// paste explains itself in the account's stream and never echoes the body.
func TestABadPasteWarnsInTheAccountLogWithoutTheToken(t *testing.T) {
	client := tests.New(t)
	service := services.From(client.Context()).Miner
	id := defaultAccountID(t, client)

	// The jar parses as JSON and carries a token, but for the wrong domain,
	// so the miner refuses it. The token must not reach the log.
	client.PostJSON("/api/cookies", map[string]any{
		"cookie": `{"example.com|": {"auth-token": {"value": "leaked-token", "domain": "example.com"}}}`,
	}).AssertJSONPath("ok", false)

	lines := accountLines(t, service, id)
	if !strings.Contains(lines, "paste refused") {
		t.Fatalf("account log = %q, want a paste refusal", lines)
	}

	if strings.Contains(lines, "leaked-token") {
		t.Fatalf("account log = %q, the refused body leaked into the log", lines)
	}
}

// TestAccountLifecycleLogsTheSystemStream checks that account CRUD and the
// default promotion leave a trail in the system stream.
func TestAccountLifecycleLogsTheSystemStream(t *testing.T) {
	client := tests.New(t)
	service := services.From(client.Context()).Miner

	second := secondAccount(t, client, "Second")
	defaultID := defaultAccountID(t, client)

	if lines := systemLines(t, service); !strings.Contains(lines, "created") {
		t.Fatalf("system log = %q, want the account creation", lines)
	}

	// Deleting the default promotes the oldest remaining account, and both
	// facts land in the system stream.
	if err := service.DeleteAccount(client.Context(), defaultID); err != nil {
		t.Fatalf("DeleteAccount() error = %v", err)
	}

	lines := systemLines(t, service)
	if !strings.Contains(lines, "account 1 (default) deleted") {
		t.Fatalf("system log = %q, want the deletion", lines)
	}

	if !strings.Contains(lines, "promoted to default") {
		t.Fatalf("system log = %q, want the promotion", lines)
	}

	_ = second
}
