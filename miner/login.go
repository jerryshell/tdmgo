package miner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Errors the device login flow reports.
var (
	// ErrDeviceCodeExpired reports a login code the person never entered in
	// time; a fresh code is needed.
	ErrDeviceCodeExpired = errors.New("device login code expired")
	// ErrDeviceCodeDenied reports that Twitch rejected the code or the person
	// denied the request.
	ErrDeviceCodeDenied = errors.New("device login was denied")
)

// DeviceCode is one pending device login: the person opens the verification
// page and enters the user code.
type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	Interval        int    `json:"interval"`
	ExpiresIn       int    `json:"expires_in"`
}

// Poll reports what one token poll answered.
type Poll struct {
	// Token is the access token once Twitch grants it.
	Token string
	// Pending reports that the person has not confirmed the code yet.
	Pending bool
	// SlowDown reports that Twitch asked for a longer interval.
	SlowDown bool
	// Expired reports that the code ran out; a fresh one is needed.
	Expired bool
}

// The device grant is issued to Twitch's public clients only, and Twitch
// refuses it for the Android app client this miner uses for GraphQL. Its
// mobile web client answers it, so the login asks with that identity and the
// matching browser user agent. A grant is tied to the client that asked, which
// the sign-in flow checks before it keeps the token.
const (
	deviceClientID  = "r8s4dac0uhzifbpu9sjdiwzctle17ff"
	deviceOrigin    = "https://m.twitch.tv"
	deviceUserAgent = "Mozilla/5.0 (Linux; Android 16) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/156.0.8078.54 Mobile Safari/537.36"
)

// RequestDeviceCode starts a device login. These OAuth endpoints need no
// authorization, so the token is not used and an empty one works.
func (c *Client) RequestDeviceCode(ctx context.Context) (DeviceCode, error) {
	form := url.Values{
		"client_id": {deviceClientID},
		"scopes":    {""},
	}

	body, status, err := c.doDeviceForm(ctx, c.DeviceCodeURL, form)
	if err != nil {
		return DeviceCode{}, err
	}

	if status != http.StatusOK {
		return DeviceCode{}, fmt.Errorf("device code: unexpected status %d", status)
	}

	var code DeviceCode
	if err := json.Unmarshal(body, &code); err != nil {
		return DeviceCode{}, fmt.Errorf("decode device code: %w", err)
	}

	if code.DeviceCode == "" || code.UserCode == "" || code.VerificationURI == "" {
		return DeviceCode{}, errors.New("device code: Twitch answered without a code")
	}

	if code.Interval <= 0 {
		code.Interval = 5
	}

	if code.ExpiresIn <= 0 {
		code.ExpiresIn = 1800
	}

	return code, nil
}

// PollDeviceCode asks once whether the person confirmed the code. A 400 means
// Twitch is still waiting, which the Poll fields describe.
func (c *Client) PollDeviceCode(ctx context.Context, deviceCode string, interval int) (Poll, error) {
	if interval <= 0 {
		interval = 5
	}

	form := url.Values{
		"client_id":   {deviceClientID},
		"device_code": {deviceCode},
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
	}

	body, status, err := c.doDeviceForm(ctx, c.TokenURL, form)
	if err != nil {
		return Poll{}, err
	}

	switch status {
	case http.StatusOK:
		var granted struct {
			AccessToken string `json:"access_token"`
		}
		if err := json.Unmarshal(body, &granted); err != nil {
			return Poll{}, fmt.Errorf("decode device token: %w", err)
		}

		if granted.AccessToken == "" {
			return Poll{}, errors.New("device token: Twitch answered without a token")
		}

		return Poll{Token: granted.AccessToken}, nil
	case http.StatusBadRequest:
		var rejected struct {
			Error string `json:"error"`
		}
		if err := json.Unmarshal(body, &rejected); err != nil {
			return Poll{Pending: true}, nil
		}

		switch rejected.Error {
		case "slow_down":
			return Poll{Pending: true, SlowDown: true}, nil
		case "expired_token":
			return Poll{}, ErrDeviceCodeExpired
		case "access_denied":
			return Poll{}, ErrDeviceCodeDenied
		default:
			// authorization_pending and anything else Twitch adds: keep waiting.
			return Poll{Pending: true}, nil
		}
	default:
		return Poll{}, fmt.Errorf("device token: unexpected status %d", status)
	}
}

// RevokeToken invalidates the account's token at Twitch, so a signed-out
// session cannot be restored with it.
//
// Twitch matches a token to the client that minted it, and the token in the
// jar may come from any first-party client: the device login asks with the
// mobile web one, a pasted jar with the web one, and the miner's own requests
// with the Android one. The revoke is tried with each of them until one is
// accepted, so a sign-out really ends the session.
func (c *Client) RevokeToken(ctx context.Context) error {
	var last error

	for _, clientID := range []string{deviceClientID, DefaultClientID, webClientID} {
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

// doDeviceForm posts a form as the client that holds the device grant. Twitch
// matches the client id, the user agent and the origin of the request, so these
// three travel together.
func (c *Client) doDeviceForm(ctx context.Context, url string, form url.Values) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, 0, err
	}

	req.Header.Set("User-Agent", deviceUserAgent)
	req.Header.Set("Client-Id", deviceClientID)
	req.Header.Set("X-Device-Id", c.deviceID)
	req.Header.Set("Accept-Language", "en-US")
	req.Header.Set("Origin", deviceOrigin)
	req.Header.Set("Referer", deviceOrigin)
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
