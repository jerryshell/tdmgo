package miner

import (
	"context"
	"net/http"
	"net/http/httptest"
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

		if client != deviceClientID {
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

	if len(tried) != 1 || tried[0] != deviceClientID {
		t.Fatalf("tried clients %v, want the device client alone", tried)
	}
}
