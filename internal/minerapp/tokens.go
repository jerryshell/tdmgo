package minerapp

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/miner"
	"app/models"
)

// ErrNoSignIn reports an action that needs a signed-in account.
var ErrNoSignIn = errors.New("no Twitch token stored; sign in first")

// SignInInfo describes the account's stored token for the interface and for
// diagnostics, never the token itself.
type SignInInfo struct {
	SignedIn  bool       `json:"signed_in"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// SignInInfo reads the facts of the account's stored token.
func (s *Service) SignInInfo(ctx context.Context, accountID int64) SignInInfo {
	row, err := model.Query[models.AccountToken]().Where("account_id", "=", accountID).First(ctx)
	if err != nil {
		return SignInInfo{}
	}

	updatedAt := row.UpdatedAt

	return SignInInfo{SignedIn: true, UpdatedAt: &updatedAt}
}

// StoredToken returns the account's token. ok is false when the account is
// signed out.
func (s *Service) StoredToken(ctx context.Context, accountID int64) (token string, ok bool, err error) {
	row, err := model.Query[models.AccountToken]().Where("account_id", "=", accountID).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return "", false, nil
		}

		return "", false, err
	}

	if row.Token == "" {
		return "", false, nil
	}

	return row.Token, true, nil
}

// storeToken writes the account's token. Twitch must have accepted it before
// it reaches here.
func (s *Service) storeToken(ctx context.Context, accountID int64, token string) error {
	if _, err := miner.ParseToken(token); err != nil {
		return err
	}

	now := date.Now(ctx).UTC()

	_, err := db.Table("account_tokens").Upsert(ctx,
		[]db.Values{{"account_id": accountID, "token": token, "created_at": now, "updated_at": now}},
		[]string{"account_id"}, []string{"token", "updated_at"},
	)
	if err != nil {
		return err
	}

	s.logTo(accountID, miner.LevelInfo, "token stored")

	return nil
}

// deleteToken removes the account's token row, so a signed-out account waits
// for a fresh sign-in.
func (s *Service) deleteToken(ctx context.Context, accountID int64) error {
	_, err := db.Exec(ctx, "delete from account_tokens where account_id = ?", accountID)
	if err == nil {
		s.logTo(accountID, miner.LevelInfo, "token deleted")
	}

	return err
}
