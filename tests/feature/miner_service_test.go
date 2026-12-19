package feature_test

import (
	"sync"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/miner"
	"app/models"
	"app/services"
	"app/tests"
)

// account returns the default account's ID for single-account tests.
func account(t *testing.T, client *laraveltest.Client) int64 {
	t.Helper()

	return defaultAccountID(t, client)
}

func TestTheMinerServicePersistsSettings(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := account(t, client)

	want := miner.Settings{
		PriorityMode:      miner.PriorityEndingSoonest,
		PriorityOnly:      true,
		Priority:          []string{"Overwatch"},
		Exclude:           []string{"Fortnite"},
		ConnectionQuality: 3,
		RefreshInterval:   120,
	}

	if err := service.UpdateSettings(ctx, id, want); err != nil {
		t.Fatalf("UpdateSettings() error = %v", err)
	}

	got, err := service.Settings(ctx, id)
	if err != nil {
		t.Fatalf("Settings() error = %v", err)
	}

	if got.PriorityMode != want.PriorityMode || got.RefreshInterval != want.RefreshInterval {
		t.Fatalf("settings = %+v, want %+v", got, want)
	}

	if got.ConnectionQuality != 3 || len(got.Priority) != 1 || len(got.Exclude) != 1 {
		t.Fatalf("settings = %+v, want the quality and both lists", got)
	}
}

func TestTheMinerServiceCountsStoredClaims(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := account(t, client)

	now := time.Now().UTC()
	claims := []models.Claim{
		{DropID: "drop-a", DropName: "A", Game: "Game", ClaimedAt: now},
		{DropID: "drop-b", DropName: "B", Game: "Game", ClaimedAt: now},
		// Yesterday's claim counts in the total but not in today.
		{DropID: "drop-c", DropName: "C", Game: "Game", ClaimedAt: now.Add(-24 * time.Hour)},
	}

	if err := service.StoreClaims(ctx, id, claims); err != nil {
		t.Fatalf("StoreClaims() error = %v", err)
	}

	// A repeated drop ID is ignored by the unique index, not counted twice.
	if err := service.StoreClaims(ctx, id, claims); err != nil {
		t.Fatalf("second StoreClaims() error = %v", err)
	}

	total, today, err := service.ClaimCounts(ctx, id)
	if err != nil {
		t.Fatalf("ClaimCounts() error = %v", err)
	}

	if total != 3 || today != 2 {
		t.Fatalf("counts = %d total, %d today, want 3 and 2", total, today)
	}

	stored, err := service.Claims(ctx, id, 10)
	if err != nil {
		t.Fatalf("Claims() error = %v", err)
	}

	if len(stored) != 3 {
		t.Fatalf("stored claims = %d, want 3", len(stored))
	}
}

func TestStopAndStartFlipTheSnapshot(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	id := account(t, client)
	service.StopAccount(ctx, id)

	if !service.Snapshot(ctx, id).Stopped {
		t.Fatal("snapshot is not stopped after StopAccount()")
	}

	service.StartAccount(ctx, id)
	t.Cleanup(service.Stop)

	if service.Snapshot(ctx, id).Stopped {
		t.Fatal("snapshot is still stopped after StartAccount()")
	}
}

// TestAStoppedAccountStaysStoppedAfterABoot checks the promise the button
// makes: stopping survives a restart. The boot path is Start, which a restart
// calls, so the test stops the loop, boots again, and expects it to stay down.
func TestAStoppedAccountStaysStoppedAfterABoot(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	id := account(t, client)
	service.StopAccount(ctx, id)

	stopped, err := service.Settings(ctx, id)
	if err != nil {
		t.Fatalf("Settings() error = %v", err)
	}

	if !stopped.Stopped {
		t.Fatal("StopAccount() did not store the stopped flag")
	}

	// A restart ends every loop, then starts the accounts that may run.
	service.Stop()
	service.Start(ctx)
	t.Cleanup(service.Stop)

	if service.Running(id) {
		t.Fatal("a restart started mining for an account that was stopped")
	}

	if !service.Snapshot(ctx, id).Stopped {
		t.Fatal("the stopped account lost its state across a restart")
	}

	// StartAccount is the way back.
	service.StartAccount(ctx, id)

	again, err := service.Settings(ctx, id)
	if err != nil {
		t.Fatalf("Settings() error = %v", err)
	}

	if again.Stopped {
		t.Fatal("StartAccount() left the stopped flag set")
	}
}

func TestTheDeviceIDIsCreatedOnceAndKept(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	first, err := service.DeviceID(ctx, account(t, client))
	if err != nil {
		t.Fatalf("DeviceID() error = %v", err)
	}

	if len(first) != 36 {
		t.Fatalf("device ID = %q, want a UUID", first)
	}

	second, err := service.DeviceID(ctx, account(t, client))
	if err != nil {
		t.Fatalf("second DeviceID() error = %v", err)
	}

	if second != first {
		t.Fatalf("device ID changed: %q then %q", first, second)
	}
}

func TestStartingTheMinerDoesNotBlockTheStatusEndpoint(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	started := make(chan struct{})

	go func() {
		service.Start(ctx)
		close(started)
	}()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("Start() blocked: check for a lock taken twice")
	}

	t.Cleanup(service.Stop)

	// The status handler reads a snapshot, which must not wait on Start.
	client.GetJSON("/api/status").AssertOK()
}

func TestStoppingTheMinerStopsTheLiveWebsocket(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	// No token: the engine stays logged out, and no socket is started.
	id := account(t, client)
	service.StartAccount(ctx, id)
	t.Cleanup(service.Stop)

	if service.Snapshot(ctx, id).State != miner.StateLoggedOut {
		t.Fatalf("state = %q, want logged_out without a token", service.Snapshot(ctx, id).State)
	}

	service.Stop()

	if service.Running(id) {
		t.Fatal("Running() = true after Stop()")
	}
}

func TestTheEnvironmentProxyFillsAnEmptySetting(t *testing.T) {
	// TDMGO_PROXY seeds the setting until one is stored, so a server can set it
	// once in the environment.
	client := tests.New(t, laraveltest.Env(map[string]string{
		"TDMGO_PROXY": "http://127.0.0.1:7890",
	}))

	id := account(t, client)
	settings, err := services.From(client.Context()).Miner.Settings(client.Context(), id)
	if err != nil {
		t.Fatalf("Settings() error = %v", err)
	}

	if settings.Proxy != "http://127.0.0.1:7890" {
		t.Fatalf("proxy = %q, want the environment value", settings.Proxy)
	}

	// A stored setting wins over the environment.
	if err := services.From(client.Context()).Miner.UpdateSettings(client.Context(), id, miner.Settings{
		PriorityMode: miner.PriorityEndingSoonest, Proxy: "",
	}); err != nil {
		t.Fatalf("UpdateSettings() error = %v", err)
	}

	settings, err = services.From(client.Context()).Miner.Settings(client.Context(), id)
	if err != nil {
		t.Fatalf("Settings() error = %v", err)
	}

	if settings.Proxy != "" {
		t.Fatalf("proxy = %q, want the stored empty value to win", settings.Proxy)
	}
}

// TestStartAndStopAtOnceAgreeOnOneState guards the three facts a switch owns:
// the stored stop flag, the engine's stopped flag and the running loop. Two
// calls at once must leave either a running account that is not stopped or a
// stopped account that is not running, never a mix.
func TestStartAndStopAtOnceAgreeOnOneState(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := account(t, client)
	t.Cleanup(service.Stop)

	for round := range 25 {
		gate := make(chan struct{})
		var wg sync.WaitGroup

		wg.Add(2)

		go func() {
			defer wg.Done()
			<-gate
			service.StartAccount(db.Concurrent(ctx), id)
		}()

		go func() {
			defer wg.Done()
			<-gate
			service.StopAccount(db.Concurrent(ctx), id)
		}()

		close(gate)
		wg.Wait()

		snapshot := service.Snapshot(ctx, id)
		running := service.Running(id)

		if running == snapshot.Stopped {
			t.Fatalf("round %d: running = %v and stopped = %v; want exactly one: state = %q",
				round, running, snapshot.Stopped, snapshot.State)
		}

		if snapshot.Stopped && snapshot.State != miner.StateStopped {
			t.Fatalf("round %d: stopped but state = %q", round, snapshot.State)
		}
	}
}
