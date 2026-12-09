package minerapp

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"go.laravel.com/config"

	"app/miner"
	"app/models"
)

// serviceWithRuntime builds a service with one account runtime whose claim
// writes run through the hook.
func serviceWithRuntime(hook func(ctx context.Context, accountID int64, claims []models.Claim) error) (*Service, *runtime, *miner.LogBuffer) {
	buffer := miner.NewLogBuffer(10)
	service := &Service{runtimes: map[int64]*runtime{}, recordClaims: hook, events: miner.NewLogBuffer(10)}
	rt := &runtime{accountID: 1, log: buffer}
	service.runtimes[1] = rt

	return service, rt, buffer
}

func TestStoreClaimRecordsTheEngineEvent(t *testing.T) {
	t.Parallel()

	var stored []models.Claim
	var storedAccount int64

	service, rt, _ := serviceWithRuntime(func(_ context.Context, accountID int64, claims []models.Claim) error {
		storedAccount = accountID
		stored = append(stored, claims...)

		return nil
	})
	rt.claimCtx = context.Background()

	claimedAt := time.Date(2026, 12, 6, 7, 30, 0, 0, time.UTC)
	service.storeClaim(1, miner.ClaimEvent{
		DropID:     "drop-1",
		DropName:   "Esports Loot Box",
		CampaignID: "campaign-1",
		Game:       "Overwatch",
		Rewards:    "Loot Box",
		ClaimedAt:  claimedAt,
	})

	if len(stored) != 1 {
		t.Fatalf("stored claims = %d, want 1", len(stored))
	}

	claim := stored[0]
	if storedAccount != 1 || claim.AccountID != 1 {
		t.Fatalf("claim = %+v (account %d), want it stamped with account 1", claim, storedAccount)
	}

	if claim.DropID != "drop-1" || claim.CampaignID != "campaign-1" || claim.Game != "Overwatch" {
		t.Fatalf("stored claim = %+v, want the engine event fields", claim)
	}

	if claim.DropName != "Esports Loot Box" || claim.Rewards != "Loot Box" || !claim.ClaimedAt.Equal(claimedAt) {
		t.Fatalf("stored claim = %+v, want the drop name, rewards and time", claim)
	}
}

func TestStoreClaimSurvivesAStorageFailure(t *testing.T) {
	t.Parallel()

	service, rt, buffer := serviceWithRuntime(func(context.Context, int64, []models.Claim) error {
		return context.DeadlineExceeded
	})

	rt.claimCtx = context.Background()

	// A failed write must not panic the engine goroutine.
	service.storeClaim(1, miner.ClaimEvent{DropID: "drop-1", DropName: "Drop"})

	entries := buffer.Entries(0, 0)
	if len(entries) != 1 || entries[0].Level != miner.LevelWarn {
		t.Fatalf("log = %+v, want one warning", entries)
	}
}

func TestStoreClaimWithoutARunningMinerIsSkipped(t *testing.T) {
	t.Parallel()

	service, _, buffer := serviceWithRuntime(func(context.Context, int64, []models.Claim) error {
		t.Error("the hook must not run without an application scope")
		return nil
	})

	// No claim context: the write must be skipped with a warning, not a panic.
	service.storeClaim(1, miner.ClaimEvent{DropID: "drop-1", DropName: "Drop"})

	entries := buffer.Entries(0, 0)
	if len(entries) != 1 || entries[0].Level != miner.LevelWarn {
		t.Fatalf("log = %+v, want one warning", entries)
	}
}

func TestStoreClaimForADeletedAccountIsSkipped(t *testing.T) {
	t.Parallel()

	service, _, _ := serviceWithRuntime(func(context.Context, int64, []models.Claim) error {
		t.Error("the hook must not run for an account without a runtime")
		return nil
	})

	// No runtime at all: the claim must be skipped, not panic.
	service.storeClaim(42, miner.ClaimEvent{DropID: "drop-1", DropName: "Drop"})
}

func TestSettingsStringsRoundTripThroughTheDatabaseEncoding(t *testing.T) {
	t.Parallel()

	value := "any stored string"

	if got := decodeString(jsonString(value), ""); got != value {
		t.Fatalf("round trip = %q, want %q", got, value)
	}
}

func TestSameDayUsesTheGivenLocation(t *testing.T) {
	t.Parallel()

	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Skipf("timezone database unavailable: %v", err)
	}

	now := time.Date(2026, 12, 6, 1, 0, 0, 0, time.UTC) // Dec 6, 10:00 in Tokyo

	// 23:30 UTC on Dec 5 is Dec 6 08:30 in Tokyo, so it counts as today.
	if !sameDay(time.Date(2026, 12, 5, 23, 30, 0, 0, time.UTC), now, tokyo) {
		t.Fatal("sameDay() = false, want true: both fall on December 6 in Tokyo")
	}

	// 14:30 UTC on Dec 5 is Dec 5 23:30 in Tokyo, so it is yesterday.
	if sameDay(time.Date(2026, 12, 5, 14, 30, 0, 0, time.UTC), now, tokyo) {
		t.Fatal("sameDay() = true, want false: Tokyo is still on December 5")
	}

	// Two instants can share a UTC day and still be different Tokyo days.
	early := time.Date(2026, 12, 5, 15, 30, 0, 0, time.UTC) // Dec 6 00:30 in Tokyo
	late := time.Date(2026, 12, 5, 14, 30, 0, 0, time.UTC)  // Dec 5 23:30 in Tokyo

	if sameDay(early, late, tokyo) {
		t.Fatal("sameDay() = true in Tokyo, want false")
	}

	if !sameDay(early, late, time.UTC) {
		t.Fatal("sameDay() = false in UTC, want true")
	}
}

func TestRuntimeLifecycleStartsAndStopsOneAccount(t *testing.T) {
	t.Parallel()

	service, rt, _ := serviceWithRuntime(nil)

	engine := miner.NewEngine(miner.EngineOptions{Log: rt.log, OnClaim: func(miner.ClaimEvent) {}})
	rt.engine = engine

	if service.Running(1) {
		t.Fatal("Running() = true before Start")
	}

	rt.start(context.Background(), engine)
	rt.stop()

	if service.Running(1) {
		t.Fatal("Running() = true after Stop()")
	}

	// A second stop is safe.
	rt.stop()
}

// TestStopOnSignalEndsEveryMiningLoop guards the process's last moments: the
// mining loops outlive the server's own shutdown, so a signal that ended the
// process mid-beat left Twitch waiting on a connection that never closed.
func TestStopOnSignalEndsEveryMiningLoop(t *testing.T) {
	t.Parallel()

	service, rt, _ := serviceWithRuntime(func(context.Context, int64, []models.Claim) error { return nil })
	rt.running = true

	signals := make(chan os.Signal, 1)
	done := make(chan struct{})

	go func() {
		service.StopOnSignal(signals)
		close(done)
	}()

	signals <- os.Interrupt
	<-done

	if rt.runningNow() {
		t.Fatal("the mining loop still runs after the signal")
	}

	entries := service.SystemLog().Entries(0, 0)
	if len(entries) != 1 || entries[0].Level != miner.LevelInfo {
		t.Fatalf("system log = %+v, want one info line saying the miner stopped", entries)
	}
}

// TestTheAccountLogSinkNamesTheAccount guards the line a log file gets when
// several accounts write to it: every line says which account it belongs to,
// so an operator reads the miner without opening its interface.
func TestTheAccountLogSinkNamesTheAccount(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	log := newAccountLog(7, miner.LevelCall, &out)
	log.Info("beat sent")
	log.Warn("channel is silent")

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("the account sink wrote %d lines, want 2:\n%s", len(lines), out.String())
	}

	for _, line := range lines {
		if !strings.HasPrefix(line, "account=7 ") {
			t.Errorf("line %q does not start with account=7", line)
		}
	}

	if !strings.Contains(out.String(), "beat sent") {
		t.Errorf("the account sink dropped the informational line:\n%s", out.String())
	}

	// The same level as the system stream: the buffer keeps everything, the
	// sink keeps what the level asks for.
	var quiet bytes.Buffer
	newAccountLog(8, miner.LevelWarn, &quiet).Info("not written")

	if quiet.Len() != 0 {
		t.Errorf("the warning sink kept an informational line: %s", quiet.String())
	}
}

// TestAnUnreadableLogLevelSaysSoOnce guards the fallback a misspelled value
// takes: the process log keeps warnings and errors, and one line names the
// value, so a person finds the typo instead of wondering why the log is quiet.
func TestAnUnreadableLogLevelSaysSoOnce(t *testing.T) {
	t.Parallel()

	env := config.NewEnv(map[string]string{envLogLevel: "verbose"})
	log, level := newSystemLog(env)

	if level != miner.LevelWarn {
		t.Errorf("level = %q, want the warning fallback", level)
	}

	entries := log.Entries(0, 0)
	if len(entries) != 1 {
		t.Fatalf("system log = %+v, want one warning line about the level", entries)
	}

	if entries[0].Level != miner.LevelWarn || !strings.Contains(entries[0].Message, "verbose") {
		t.Errorf("system log = %+v, want one warning naming the value", entries)
	}
}
