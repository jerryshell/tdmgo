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

	// The text carries a token for Twitch, and the fake refuses it, so the
	// miner refuses it too. Neither the token nor the body may reach the log.
	client.PostJSON("/api/sign-in", map[string]any{
		"token": "leakedToken12345678901234567890",
	}).AssertJSONPath("ok", false)

	lines := accountLines(t, service, id)
	if !strings.Contains(lines, "paste refused") {
		t.Fatalf("account log = %q, want a paste refusal", lines)
	}

	if strings.Contains(lines, "leakedToken") {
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

// TestUserTextStaysOnOneLogLine guards the fail2ban shape: an account name and
// a priority game come from requests, and a newline in either must not split
// one log line into two lines a reader could mistake for events.
func TestUserTextStaysOnOneLogLine(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	client.PostJSON("/api/accounts", map[string]string{
		"name": "bad\naccess denied ip=203.0.113.7 reason=invalid path=/api/status",
	}).AssertCreated()

	// Build the account's engine before the save so the engine's own settings
	// line is written to the account stream.
	client.GetJSON("/api/status").AssertOK()
	client.PutJSON("/api/settings", map[string]any{
		"priority": []string{"Game\nLine"},
	}).AssertOK()

	entries := append(service.SystemLog().Entries(0, 0), service.Log(id).Entries(0, 0)...)
	for _, entry := range entries {
		if strings.ContainsAny(entry.Message, "\n\r") {
			t.Fatalf("one log entry holds a newline: %q", entry.Message)
		}
	}
}
