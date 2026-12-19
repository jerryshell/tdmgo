package minerapp

import (
	"context"
	"errors"
	"fmt"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/internal/logsafe"
	"app/models"
)

// ErrNoAccount reports that no account exists: every account was deleted, or
// none was added yet.
var ErrNoAccount = errors.New("no account exists; add one on the Accounts page")

// ErrAccountNameTaken reports a name another account already holds. It is the
// caller's mistake, so handlers answer 422 rather than 500.
var ErrAccountNameTaken = errors.New("an account with that name already exists")

// AccountSummary describes one account for the dashboard strip.
type AccountSummary struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Default      bool   `json:"default"`
	Login        string `json:"login"`
	State        string `json:"state"`
	Detail       string `json:"detail"`
	Running      bool   `json:"running"`
	Stopped      bool   `json:"stopped"`
	Game         string `json:"game"`
	GameSlug     string `json:"game_slug"`
	Campaign     string `json:"campaign"`
	ClaimedToday int    `json:"claimed_today"`
	ClaimedTotal int    `json:"claimed_total"`
}

// Accounts lists the accounts, oldest first.
func (s *Service) Accounts(ctx context.Context) ([]models.Account, error) {
	return model.Query[models.Account]().OrderBy("id").Get(ctx)
}

// DefaultAccountID returns the account the interface opens.
func (s *Service) DefaultAccountID(ctx context.Context) (int64, error) {
	account, err := model.Query[models.Account]().Where("is_default", "=", true).First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			return 0, ErrNoAccount
		}

		return 0, err
	}

	return account.ID, nil
}

// AccountExists reports whether an account with the ID is stored.
func (s *Service) AccountExists(ctx context.Context, accountID int64) (bool, error) {
	accounts, err := model.Query[models.Account]().Where("id", "=", accountID).Get(ctx)
	if err != nil {
		return false, err
	}

	return len(accounts) == 1, nil
}

// CreateAccount adds an account. It mines nothing until it is signed in. The
// first account added while no default exists takes the flag, so the interface
// has an account to open after the last deletion.
//
// The read of the flag and the insert are one piece, held with DeleteAccount's
// own: decided from a read of their own, two creates at once were both the
// first account, and a create beside the deletion of the last account made an
// account no page could open.
func (s *Service) CreateAccount(ctx context.Context, name string) (models.Account, error) {
	s.accountsMu.Lock()
	defer s.accountsMu.Unlock()

	account := models.Account{Name: name}

	if _, err := s.DefaultAccountID(ctx); errors.Is(err, ErrNoAccount) {
		account.IsDefault = true
	} else if err != nil {
		return models.Account{}, err
	}

	if err := model.Create(ctx, &account); err != nil {
		if db.IsUniqueViolation(err) {
			return models.Account{}, fmt.Errorf("%w: %q", ErrAccountNameTaken, name)
		}

		return models.Account{}, err
	}

	s.events.Info("account %d (%s) created", account.ID, logsafe.Line(account.Name))

	return account, nil
}

// RenameAccount changes an account's name. The default account renames too,
// because its identity lives in the is_default flag and not in the name.
func (s *Service) RenameAccount(ctx context.Context, accountID int64, name string) error {
	account, err := model.Find[models.Account](ctx, accountID)
	if err != nil {
		return err
	}

	account.Name = name

	if err := model.Save(ctx, &account); err != nil {
		if db.IsUniqueViolation(err) {
			return fmt.Errorf("%w: %q", ErrAccountNameTaken, name)
		}

		return err
	}

	s.events.Info("account %d renamed to %s", accountID, logsafe.Line(name))

	return nil
}

// DeleteAccount stops the account's engine, revokes its token at Twitch, and
// removes the token, settings, and claims.
//
// The revoke comes first and its failure does not stop the delete: the row is a
// credential, so leaving it behind is worse than a Twitch request that did not
// arrive. A failed revoke is logged, because a token that outlives its account
// is a fact the logs must carry.
func (s *Service) DeleteAccount(ctx context.Context, accountID int64) error {
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()

	account, err := model.Find[models.Account](ctx, accountID)
	if err != nil {
		return err
	}

	s.runMu.Lock()
	s.mu.Lock()
	rt := s.runtimes[accountID]
	delete(s.runtimes, accountID)
	s.mu.Unlock()

	// The run lock covers the stop as well as the map removal, so a start
	// beside this delete cannot revive the account's loop after it is gone.
	if rt != nil {
		rt.stop()
	}
	s.runMu.Unlock()

	if err := s.revokeToken(ctx, accountID); err != nil {
		s.events.Warn("could not revoke the token of account %d (%s), so it stays valid at Twitch: %s",
			account.ID, logsafe.Line(account.Name), err.Error())
	} else {
		s.events.Info("revoked the token of account %d (%s) at Twitch", account.ID, logsafe.Line(account.Name))
	}

	s.events.Info("account %d (%s) deleted", account.ID, logsafe.Line(account.Name))

	// The rows go and the default flag is settled in one piece, so a create
	// that runs beside this one sees either the account before the delete or
	// the list after it, never a list with no default.
	s.accountsMu.Lock()
	defer s.accountsMu.Unlock()

	err = db.Transaction(ctx, func(ctx context.Context) error {
		for _, table := range []string{"settings", "claims", "account_tokens"} {
			if _, err := db.Exec(ctx, "delete from "+table+" where account_id = ?", accountID); err != nil {
				return err
			}
		}

		if err := model.Delete(ctx, &account); err != nil {
			return err
		}

		return s.ensureDefaultLocked(ctx)
	})
	if err != nil {
		s.events.Warn("account %d deletion failed: %s", accountID, err.Error())

		return err
	}

	s.events.Info("account %d (%s) removed; its settings and claims are gone", account.ID, logsafe.Line(account.Name))

	return nil
}

// ensureDefaultLocked hands the default flag to the oldest account whenever no
// account holds it, so the interface always has one account to open while
// accounts exist. It runs after a deletion, and it repairs an install that an
// older version left with accounts and no default. The caller holds accountsMu
// and the database transaction.
func (s *Service) ensureDefaultLocked(ctx context.Context) error {
	_, err := s.DefaultAccountID(ctx)
	if err == nil {
		return nil
	}

	if !errors.Is(err, ErrNoAccount) {
		return err
	}

	next, err := model.Query[models.Account]().OrderBy("id").First(ctx)
	if err != nil {
		if db.IsNotFound(err) {
			s.events.Info("no account remains; the miner waits for a new sign-in")

			return nil
		}

		return err
	}

	next.IsDefault = true

	if err := model.Save(ctx, &next); err != nil {
		return err
	}

	s.events.Info("account %d (%s) promoted to default", next.ID, logsafe.Line(next.Name))

	return nil
}

// Overview summarizes every account for the dashboard strip.
func (s *Service) Overview(ctx context.Context) []AccountSummary {
	accounts, err := s.Accounts(ctx)
	if err != nil {
		return nil
	}

	summaries := make([]AccountSummary, 0, len(accounts))
	for _, account := range accounts {
		snapshot := s.Snapshot(ctx, account.ID)
		total, today, _ := s.ClaimCounts(ctx, account.ID)

		summary := AccountSummary{
			ID:           account.ID,
			Name:         account.Name,
			Default:      account.IsDefault,
			Login:        snapshot.Login,
			State:        snapshot.State,
			Detail:       snapshot.Detail,
			Running:      s.Running(account.ID),
			Stopped:      snapshot.Stopped,
			ClaimedToday: today,
			ClaimedTotal: total,
		}

		if snapshot.Channel != nil {
			summary.Game = snapshot.Channel.Game.Name
			summary.GameSlug = snapshot.Channel.Game.Slug
		}

		if snapshot.Campaign != nil {
			summary.Campaign = snapshot.Campaign.Name
		}

		summaries = append(summaries, summary)
	}

	return summaries
}
