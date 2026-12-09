package feature_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/migrations"
	"app/models"
	"app/services"
	"app/tests"
)

// deviceIDKey is the settings key the device ID is stored under.
const deviceIDKey = "device_id"

// TestEachAccountGetsItsOwnDeviceID checks that the ID Twitch sees belongs to
// the account. One install with two accounts has to look like two devices to
// Twitch, or the accounts are one device that watches a channel twice.
func TestEachAccountGetsItsOwnDeviceID(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	first := defaultAccountID(t, client)
	second := secondAccount(t, client, "Second").ID

	firstID, err := service.DeviceID(ctx, first)
	if err != nil {
		t.Fatalf("DeviceID() error = %v", err)
	}

	if len(firstID) != 36 {
		t.Fatalf("device ID = %q, want a UUID", firstID)
	}

	secondID, err := service.DeviceID(ctx, second)
	if err != nil {
		t.Fatalf("DeviceID() for the second account error = %v", err)
	}

	if secondID == firstID {
		t.Fatalf("both accounts use the device ID %q", firstID)
	}

	again, err := service.DeviceID(ctx, first)
	if err != nil {
		t.Fatalf("second DeviceID() error = %v", err)
	}

	if again != firstID {
		t.Fatalf("the account's device ID changed: %q then %q", firstID, again)
	}

	// Each value lives in the account's own bucket.
	for id, want := range map[int64]string{first: firstID, second: secondID} {
		rows, err := model.Query[models.Setting]().Where("account_id", "=", id).Where("key", "=", deviceIDKey).Get(ctx)
		if err != nil {
			t.Fatalf("read the settings of account %d: %v", id, err)
		}

		if len(rows) != 1 {
			t.Fatalf("account %d holds %d %s row(s), want 1", id, len(rows), deviceIDKey)
		}

		if got := decodeStoredString(t, rows[0].Value); got != want {
			t.Fatalf("account %d stores %q, want %q", id, got, want)
		}
	}

	shared, err := model.Query[models.Setting]().Where("account_id", "=", 0).Where("key", "=", deviceIDKey).Get(ctx)
	if err != nil {
		t.Fatalf("read the shared bucket: %v", err)
	}

	if len(shared) != 0 {
		t.Fatalf("the shared bucket holds a %s row: %+v", deviceIDKey, shared)
	}
}

// TestTheDeviceIDMigrationDropsTheSharedRow checks the upgrade that made the
// device ID the account's own. The install-wide row is dropped, never copied
// into the accounts: a copy would keep every account looking like one device,
// which is the bug the migration ends. A row an account already holds stays,
// and the rest of the shared bucket is untouched.
func TestTheDeviceIDMigrationDropsTheSharedRow(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()

	now := time.Now().UTC()
	for _, row := range []db.Values{
		{"account_id": 0, "key": deviceIDKey, "value": `"shared"`, "created_at": now, "updated_at": now},
		{"account_id": 0, "key": "language", "value": `"en"`, "created_at": now, "updated_at": now},
		{"account_id": defaultAccountID(t, client), "key": deviceIDKey, "value": `"own"`, "created_at": now, "updated_at": now},
	} {
		if err := db.Table("settings").Insert(ctx, row); err != nil {
			t.Fatalf("insert %v: %v", row, err)
		}
	}

	runMigration(t, ctx, "2026_12_10_000000_device_id_per_account")

	shared, err := model.Query[models.Setting]().Where("account_id", "=", 0).Where("key", "=", deviceIDKey).Get(ctx)
	if err != nil {
		t.Fatalf("read the shared bucket: %v", err)
	}

	if len(shared) != 0 {
		t.Fatalf("the migration kept the install-wide device ID: %+v", shared)
	}

	language, err := model.Query[models.Setting]().Where("account_id", "=", 0).Where("key", "=", "language").Get(ctx)
	if err != nil {
		t.Fatalf("read the shared language: %v", err)
	}

	if len(language) != 1 {
		t.Fatalf("the migration removed a shared setting it does not own: %d language row(s)", len(language))
	}

	own, err := model.Query[models.Setting]().
		Where("account_id", "=", defaultAccountID(t, client)).
		Where("key", "=", deviceIDKey).Get(ctx)
	if err != nil {
		t.Fatalf("read the account's device ID: %v", err)
	}

	if len(own) != 1 {
		t.Fatalf("the migration removed the account's own device ID: %d row(s)", len(own))
	}
}

// runMigration runs one named migration against the test database, so an
// upgrade from an older install is checked the way it runs.
func runMigration(t *testing.T, ctx context.Context, name string) {
	t.Helper()

	for _, migration := range migrations.All {
		if migration.Name != name {
			continue
		}

		if err := migration.Run(ctx); err != nil {
			t.Fatalf("migration %s failed: %v", name, err)
		}

		return
	}

	t.Fatalf("no migration is named %s", name)
}

// decodeStoredString reads a settings value, which is stored as JSON.
func decodeStoredString(t *testing.T, raw string) string {
	t.Helper()

	var value string
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatalf("decode %q: %v", raw, err)
	}

	return value
}
