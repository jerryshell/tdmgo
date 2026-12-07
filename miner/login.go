package miner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// RevokeToken invalidates the account's token at Twitch, so a signed-out
// session cannot be restored with it.
//
// Twitch matches a token to the client that minted it, and the token in the
// jar may come from any first-party client: a browser sign-in with the web
// one, a phone with the mobile web one, the miner's own requests with the
// Android one. The revoke is tried with each until one is accepted, so a
// sign-out really ends the session.
func (c *Client) RevokeToken(ctx context.Context) error {
	var last error

	for _, clientID := range []string{mobileWebClientID, DefaultClientID, webClientID} {
		form := url.Values{
			"client_id": {clientID},
			"token":     {c.token},
		}

		_, status, err := c.doForm(ctx, c.RevokeURL, form)
		if err != nil {
			last = err

			continue
		}

		if status == http.StatusOK {
			return nil
		}

		last = fmt.Errorf("revoke token: unexpected status %d", status)
	}

	return last
}

// doForm posts one form to an OAuth endpoint and returns the body and status.
func (c *Client) doForm(ctx context.Context, url string, form url.Values) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, 0, err
	}

	c.setCommonHeaders(req)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	res, err := c.http.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("oauth request: %w", err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if err != nil {
		return nil, 0, fmt.Errorf("read oauth response: %w", err)
	}

	return body, res.StatusCode, nil
}

// AuthTokenJar builds a cookie jar that carries just the auth token, in the
// aiohttp format the miner reads. A device login has no browser cookies to
// copy, so the synthesized jar is the whole session.
func AuthTokenJar(token string) []byte {
	expires := time.Now().Add(400 * 24 * time.Hour).Unix()

	jar := CookieJar{
		"www.twitch.tv|/": {
			"auth-token": {
				Value:            token,
				Domain:           "www.twitch.tv",
				Path:             "/",
				ExpiresTimestamp: &expires,
			},
		},
	}

	raw, err := json.Marshal(jar)
	if err != nil {
		// The shape above always marshals.
		return []byte("{}")
	}

	return raw
}

// TwitchLoginURL is where a browser signs in for this miner: Twitch's login
// page for the Android client, with a redirect that leaves the access token in
// the address. The person copies that address back into Settings.
//
// The device grant is not an option: Twitch issues its token to the mobile web
// client, and the token it issues is refused by GraphQL, so the token has to
// come from the client this miner asks as.
func TwitchLoginURL() string {
	redirect := url.QueryEscape("client_id=" + DefaultClientID +
		"&redirect_uri=" + url.QueryEscape("https://www.twitch.tv/") +
		"&response_type=token")

	return "https://www.twitch.tv/login?client_id=" + DefaultClientID + "&redirect_params=" + redirect
}
