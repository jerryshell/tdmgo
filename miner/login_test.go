package miner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestRevokeTriesTheClientThatMintedTheToken checks a sign-out after a device
// login: Twitch matches a token to its client, and the device grant mints with
// the mobile web client while GraphQL asks as the Android one. A revoke that
// only tried the Android id left the token valid at Twitch.
func TestRevokeTriesTheClientThatMintedTheToken(t *testing.T) {
	t.Parallel()

	var tried []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		client := r.PostFormValue("client_id")
		tried = append(tried, client)

		if client != mobileWebClientID {
			w.WriteHeader(http.StatusBadRequest)

			return
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient("token", ClientOptions{HTTPClient: server.Client()})
	client.RevokeURL = server.URL

	if err := client.RevokeToken(context.Background()); err != nil {
		t.Fatalf("RevokeToken() error = %v", err)
	}

	if len(tried) != 1 || tried[0] != mobileWebClientID {
		t.Fatalf("tried clients %v, want the device client alone", tried)
	}
}

// TestTwitchLoginURLCarriesTheClientAndTheTokenRedirect checks the address the
// page opens. The client id is the one GraphQL asks as, and the redirect is the
// one that leaves the token where a person can copy it.
func TestTwitchLoginURLCarriesTheClientAndTheTokenRedirect(t *testing.T) {
	t.Parallel()

	login := TwitchLoginURL()

	for _, want := range []string{
		"https://www.twitch.tv/login?client_id=" + DefaultClientID,
		"redirect_params=",
		"response_type%3Dtoken",
	} {
		if !strings.Contains(login, want) {
			t.Errorf("TwitchLoginURL() = %q, want it to contain %q", login, want)
		}
	}
}
