package minerapp

import (
	"context"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/miner"
	"app/models"
)

// JarInfo describes the account's stored cookie jar for diagnostics.
type JarInfo struct {
	Exists    bool       `json:"exists"`
	Bytes     int        `json:"bytes"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// JarInfo reads the facts of the account's stored jar.
func (s *Service) JarInfo(ctx context.Context, accountID int64) JarInfo {
	jar, err := model.Query[models.AccountJar]().Where("account_id", "=", accountID).First(ctx)
	if err != nil {
		return JarInfo{}
	}

	updatedAt := jar.UpdatedAt

	return JarInfo{Exists: true, Bytes: len(jar.Jar), UpdatedAt: &updatedAt}
}

// storedJar returns the account's stored jar bytes. ok is false when no jar
// is stored yet.
func (s *Service) storedJar(ctx context.Context, accountID int64) (raw []byte, ok bool, err error) {
	jar, err := model.Query[models.AccountJar]().Where("account_id", "=", accountID).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return nil, false, nil
		}

		return nil, false, err
	}

	return []byte(jar.Jar), true, nil
}

// storeJar writes the jar into the account's row. The row carries the token,
// so the jar must have parsed and Twitch must have accepted it.
func (s *Service) storeJar(ctx context.Context, accountID int64, raw []byte) error {
	if _, err := miner.ParseAuthToken(raw); err != nil {
		return err
	}

	now := time.Now().UTC()
	_, err := db.Table("account_jars").Upsert(ctx,
		[]db.Values{{"account_id": accountID, "jar": string(raw), "created_at": now, "updated_at": now}},
		[]string{"account_id"}, []string{"jar", "updated_at"},
	)
	if err == nil {
		s.logTo(accountID, miner.LevelInfo, "cookie jar stored (%d bytes)", len(raw))
	}

	return err
}

// deleteJar removes the account's jar row, so a signed-out account waits for
// a fresh sign-in.
func (s *Service) deleteJar(ctx context.Context, accountID int64) error {
	_, err := db.Exec(ctx, "delete from account_jars where account_id = ?", accountID)
	if err == nil {
		s.logTo(accountID, miner.LevelInfo, "cookie jar deleted")
	}

	return err
}
