package commands

import (
	"context"
	"fmt"

	"go.laravel.com/console"

	"app/internal/access"
)

// AccessReset deletes every access token, so a person who lost the last copy
// of a token's text gets back in from the machine itself.
//
// The line it prints is the record of the action. A console command runs in its
// own process, so it cannot write into the running miner's in-memory log, and
// the person at that terminal is the one who has to read what it did: the
// miner is open again.
type AccessReset struct{}

func (*AccessReset) Name() string { return "access:reset" }

func (*AccessReset) Description() string {
	return "Delete every access token and open the miner to anyone who can reach it"
}

func (*AccessReset) Run(ctx context.Context, c *console.Console) error {
	deleted, err := access.Reset(ctx)
	if err != nil {
		return fmt.Errorf("delete the access tokens: %w", err)
	}

	noun := "tokens"
	if deleted == 1 {
		noun = "token"
	}

	c.Line(fmt.Sprintf(
		"Deleted %d access %s. The miner is open to anyone who can reach it: create a new token now, and it becomes the admin token.",
		deleted, noun,
	))

	return nil
}
