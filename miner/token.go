package miner

import (
	"errors"
	"strings"
)

// ErrNoToken reports text that carries no Twitch access token.
var ErrNoToken = errors.New("no Twitch access token in the text")

// ParseToken reads the access token out of what a sign-in leaves behind: the
// token itself, or the address Twitch redirects to after a browser sign-in,
// such as https://www.twitch.tv/#access_token=abc123&scope=... .
//
// Nothing else is accepted. The miner keeps one credential, the token, and a
// file full of another tool's cookies is not it.
//
// The token is a credential, so never log or print it.
func ParseToken(text string) (string, error) {
	trimmed := strings.TrimSpace(text)

	if token := tokenFromAddress(trimmed); token != "" {
		return token, nil
	}

	if bareToken(trimmed) {
		return trimmed, nil
	}

	return "", ErrNoToken
}

// tokenFromAddress reads the access token a browser sign-in leaves in the
// address, such as https://www.twitch.tv/#access_token=abc123&scope=... .
func tokenFromAddress(value string) string {
	_, fragment, ok := strings.Cut(value, "#")
	if !ok {
		return ""
	}

	for _, part := range strings.Split(fragment, "&") {
		if token, found := strings.CutPrefix(part, "access_token="); found && bareToken(token) {
			return token
		}
	}

	return ""
}

// bareToken reports whether value is a Twitch access token: 30 letters and
// digits. It refuses anything else, so a stray paste explains itself instead of
// reaching Twitch.
func bareToken(value string) bool {
	if len(value) != 30 {
		return false
	}

	for _, r := range value {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}

	return true
}
