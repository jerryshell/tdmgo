package access

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// issueMu holds the first-token decision and the insert that follows it in one
// piece. Decided from a read of its own, two creations at once were both the
// first token, so both were forced to admin and the one that asked for a guest
// token was handed an admin one.
var issueMu sync.Mutex

// IssueFirst mints a token and reports whether it is the first one. The first
// token is forced to admin and the caller signs its creator in, so the person
// who turns access on is not the first one locked out.
//
// The decision and the insert are under one lock: only one caller can be told
// it closed an open miner.
func IssueFirst(ctx context.Context, name, role string) (models.AccessToken, string, bool, error) {
	issueMu.Lock()
	defer issueMu.Unlock()

	first := !Any(ctx)
	if first {
		role = models.RoleAdmin
	}

	token, plain, err := Issue(ctx, name, role)

	return token, plain, first, err
}

// Issue stores a new token under a name and returns its text. The text is kept
// encrypted so an administrator can read it again; the digest stays what a
// request is checked against.
func Issue(ctx context.Context, name, role string) (models.AccessToken, string, error) {
	plain, hash, err := Mint(role)
	if err != nil {
		return models.AccessToken{}, "", err
	}

	token := models.AccessToken{Name: name, Role: role, Hash: hash}
	if err := model.Create(ctx, &token); err != nil {
		return models.AccessToken{}, "", fmt.Errorf("store token: %w", err)
	}

	if err := Seal(ctx, token.ID, plain); err != nil {
		return models.AccessToken{}, "", err
	}

	return token, plain, nil
}

// Rotate replaces a token's text and keeps its row: the ID, the name, the role
// and the creation date stay, so the person who hands a token out does not
// have to mint a new one and name it again.
//
// The digest and the sealed text are written by one statement, so the old text
// stops working at the same moment the new one starts. The lock is the one
// IssueFirst takes, so the first-token decision is never read between the mint
// and the write.
func Rotate(ctx context.Context, id int64) (string, error) {
	issueMu.Lock()
	defer issueMu.Unlock()

	token, err := model.Find[models.AccessToken](ctx, id)
	if err != nil {
		return "", err
	}

	plain, hash, err := Mint(token.Role)
	if err != nil {
		return "", err
	}

	sealed, err := crypt.EncryptString(ctx, plain)
	if err != nil {
		return "", fmt.Errorf("seal token: %w", err)
	}

	if _, err := db.Exec(ctx,
		"update access_tokens set token_hash = ?, token_text = ?, updated_at = ? where id = ?",
		hash, sealed, time.Now().UTC(), id); err != nil {
		return "", fmt.Errorf("rotate token: %w", err)
	}

	return plain, nil
}

// Seal stores the token text encrypted with the application key.
func Seal(ctx context.Context, id int64, plain string) error {
	sealed, err := crypt.EncryptString(ctx, plain)
	if err != nil {
		return fmt.Errorf("seal token: %w", err)
	}

	if _, err := db.Exec(ctx, "update access_tokens set token_text = ? where id = ?", sealed, id); err != nil {
		return fmt.Errorf("store token text: %w", err)
	}

	return nil
}

// PurgeUnreadable revokes every token when any of them carries text this key
// cannot read. That happens after a key change, or on rows minted before the
// text was kept; either way the token cannot be handed out again, so it is
// replaced rather than carried along.
//
// Revoking the last token leaves the miner open. It logs that, so the person
// who restarts it knows to mint a new one.
func PurgeUnreadable(ctx context.Context) (int, bool) {
	tokens, err := model.Query[models.AccessToken]().Get(ctx)
	if err != nil || len(tokens) == 0 {
		return 0, false
	}

	for _, token := range tokens {
		if token.Sealed == nil || *token.Sealed == "" {
			return revokeAll(ctx)
		}

		if _, err := crypt.DecryptString(ctx, *token.Sealed); err != nil {
			return revokeAll(ctx)
		}
	}

	return 0, false
}

func revokeAll(ctx context.Context) (int, bool) {
	deleted, err := deleteAllTokens(ctx)
	if err != nil {
		return 0, false
	}

	return int(deleted), true
}

// Reset deletes every token, so the miner is open to anyone who can reach it
// again. It is the way back in when no copy of a token's text is left: the
// guard reads the table on every request, so nothing has to restart.
func Reset(ctx context.Context) (int, error) {
	deleted, err := deleteAllTokens(ctx)

	return int(deleted), err
}

// deleteAllTokens removes every token row and reports how many it removed. One
// statement opens the miner, so the startup purge and the reset command use it
// and cannot disagree about what a reset leaves behind.
func deleteAllTokens(ctx context.Context) (int64, error) {
	result, err := db.Exec(ctx, "delete from access_tokens")
	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}

// Texts returns each token's text, by ID.
func Texts(ctx context.Context) map[int64]string {
	stored, err := model.Query[models.AccessToken]().Get(ctx)
	if err != nil {
		return map[int64]string{}
	}

	out := make(map[int64]string, len(stored))
	for _, row := range stored {
		if row.Sealed == nil || *row.Sealed == "" {
			continue
		}

		plain, err := crypt.DecryptString(ctx, *row.Sealed)
		if err != nil {
			continue
		}

		out[row.ID] = plain
	}

	return out
}

// List returns every token, oldest first, without their digests.
func List(ctx context.Context) ([]models.AccessToken, error) {
	return model.Query[models.AccessToken]().OrderBy("id").Get(ctx)
}

// Rename changes a token's label.
func Rename(ctx context.Context, id int64, name string) error {
	_, err := db.Exec(ctx, "update access_tokens set name = ?, updated_at = ? where id = ?", name, time.Now().UTC(), id)

	return err
}

// Revoke deletes a token by ID, so its text stops working at once.
func Revoke(ctx context.Context, id int64) error {
	_, err := db.Exec(ctx, "delete from access_tokens where id = ?", id)

	return err
}

// Any reports whether access control is on: one token is enough.
func Any(ctx context.Context) bool {
	count, err := model.Query[models.AccessToken]().Count(ctx)

	return err == nil && count > 0
}

// Identify returns the token a digest belongs to.
func Identify(ctx context.Context, hash string) (models.AccessToken, bool) {
	token, err := byHash(ctx, hash)
	if err != nil {
		return models.AccessToken{}, false
	}

	return token, true
}

// Touch records that a token was used, at most once every few minutes so a
// polling page does not write to the database five times a second.
func Touch(ctx context.Context, token models.AccessToken) {
	if token.LastUsedAt != nil && time.Since(*token.LastUsedAt) < 5*time.Minute {
		return
	}

	_, _ = db.Exec(ctx, "update access_tokens set last_used_at = ? where id = ?", time.Now().UTC(), token.ID)
}

func byHash(ctx context.Context, hash string) (models.AccessToken, error) {
	return model.Query[models.AccessToken]().Where("token_hash", "=", hash).First(ctx)
}
