package models

import "time"

// Roles an access token grants. A guest reads the interface, an admin also
// operates it.
const (
	RoleAdmin = "admin"
	RoleGuest = "guest"
)

// AccessToken is one way in. The plain token never touches the database: only
// its SHA-256 digest is stored, so a leaked database copy cannot be used to
// sign in. Role decides what the token may do, and the token text carries the
// role in its prefix so a person can tell two tokens apart at a glance.
type AccessToken struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
	Hash string `json:"-" db:"token_hash"`
	// Sealed is the token text encrypted with the application key, so an
	// administrator can read it again. It never serializes on its own.
	Sealed     *string    `json:"-" db:"token_text"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at"`
}
