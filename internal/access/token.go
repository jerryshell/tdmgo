// Package access decides who may open the miner and what they may do. It guards
// every route when at least one token exists, and leaves the miner open when
// none does, which is the state of a fresh local install.
package access

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"fmt"
	"strings"

	"app/models"
)

// CookieName holds the digest of the token a browser signed in with, never the
// token itself.
const CookieName = "tdmgo_access"

// The role words a token starts with. They let a person tell an admin token
// from a guest token without opening anything. The words are joined with
// underscores, not hyphens: a browser breaks a double click at a hyphen, so a
// hyphenated token cannot be selected in one gesture outside this interface.
const (
	adminPrefix = "tdmgo_admin_"
	guestPrefix = "tdmgo_guest_"
)

// tokenEntropy is the number of random bytes a token carries: 160 bits, which
// is far past guessing even with a hash table of every issued token.
const tokenEntropy = 20

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// Mint makes a token for the role and returns the text a person keeps, along
// with the digest that is stored. The text is the only copy.
func Mint(role string) (plain, hash string, err error) {
	prefix, ok := prefixFor(role)
	if !ok {
		return "", "", fmt.Errorf("unknown role %q", role)
	}

	raw := make([]byte, tokenEntropy)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("mint token: %w", err)
	}

	plain = prefix + strings.ToLower(encoding.EncodeToString(raw))

	return plain, Hash(plain), nil
}

// Hash returns the digest stored for a token.
func Hash(plain string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(plain)))

	return hex.EncodeToString(sum[:])
}

// Role reports the role a token text claims. It reads the prefix only, so it
// says what a person is holding; Middleware still verifies the digest.
func Role(plain string) (string, bool) {
	trimmed := strings.TrimSpace(plain)

	switch {
	case strings.HasPrefix(trimmed, adminPrefix):
		return models.RoleAdmin, true
	case strings.HasPrefix(trimmed, guestPrefix):
		return models.RoleGuest, true
	default:
		return "", false
	}
}

func prefixFor(role string) (string, bool) {
	switch role {
	case models.RoleAdmin:
		return adminPrefix, true
	case models.RoleGuest:
		return guestPrefix, true
	default:
		return "", false
	}
}
