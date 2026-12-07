package miner

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// cookieEntry is one cookie as aiohttp writes it to disk.
type cookieEntry struct {
	Value            string `json:"value"`
	CodedValue       string `json:"coded_value"`
	Domain           string `json:"domain"`
	Path             string `json:"path"`
	ExpiresTimestamp *int64 `json:"expires_timestamp"`
}

// CookieJar is the on-disk format aiohttp writes for a cookie jar:
//
//	{"<domain>|<path>": {"<name>": {...cookie fields...}}}
//
// Older aiohttp releases group cookies by domain only, without the "|".
type CookieJar map[string]map[string]cookieEntry

var errNoAuthToken = errors.New("no auth-token cookie for www.twitch.tv")

// ParseAuthToken extracts the www.twitch.tv auth-token from cookie jar JSON.
// The token is a credential, so never log or print it.
func ParseAuthToken(raw []byte) (string, error) {
	var jar CookieJar
	if err := json.Unmarshal(raw, &jar); err != nil {
		return "", fmt.Errorf("parse cookie jar: %w", err)
	}

	var (
		token string
		found bool
	)

	for key, group := range jar {
		// Keys look like "www.twitch.tv|" (with path) or "www.twitch.tv";
		// some tools write a leading dot.
		domain, _, _ := strings.Cut(key, "|")
		domain = strings.TrimPrefix(domain, ".")
		if domain != "www.twitch.tv" && domain != "twitch.tv" {
			continue
		}

		cookie, ok := group["auth-token"]
		if !ok || cookie.Value == "" {
			continue
		}

		token, found = cookie.Value, true
		if domain == "www.twitch.tv" {
			break
		}
	}

	if !found {
		return "", errNoAuthToken
	}

	return token, nil
}
