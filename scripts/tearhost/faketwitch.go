package main

// A tiny fake for the two Twitch OAuth endpoints a sign-in and a sign-out use.
// Only validate and revoke are answered; no GraphQL request is made because
// these models never start mining.

import (
	"net/http"
	"net/http/httptest"
	"strings"

	"app/miner"
)

// The two fake Twitch tokens map to two different logins.
const (
	tokenAlice = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	tokenBob   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

type fakeIdentity struct {
	UserID string
	Login  string
}

type fakeTwitch struct {
	server     *httptest.Server
	identities map[string]fakeIdentity
}

func newFakeTwitch(identities map[string]fakeIdentity) *fakeTwitch {
	fake := &fakeTwitch{identities: identities}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/validate"):
			token := strings.TrimPrefix(r.Header.Get("Authorization"), "OAuth ")
			identity, ok := identities[token]
			if !ok {
				w.WriteHeader(http.StatusUnauthorized)

				return
			}

			_, _ = w.Write([]byte(`{"user_id":"` + identity.UserID + `","login":"` + identity.Login + `","client_id":"` + miner.DefaultClientID + `"}`))
		case strings.HasSuffix(r.URL.Path, "/revoke"):
			_ = r.ParseForm()
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))

	return fake
}

func (f *fakeTwitch) factory(token, deviceID string) *miner.Client {
	client := miner.NewClient(token, miner.ClientOptions{DeviceID: deviceID, HTTPClient: f.server.Client()})
	client.ValidateURL = f.server.URL + "/validate"
	client.RevokeURL = f.server.URL + "/revoke"

	return client
}

func (f *fakeTwitch) close() { f.server.Close() }
