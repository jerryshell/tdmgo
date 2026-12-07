package feature_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"app/miner"
	"app/services"
	"app/tests"
)

// revoker answers a sign-in and records every token a sign-out hands to Twitch.
type revoker struct {
	mu      sync.Mutex
	revoked []string
}

func (r *revoker) server(t *testing.T) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		switch {
		case strings.HasSuffix(request.URL.Path, "/validate"):
			_, _ = w.Write([]byte(`{"user_id": "1", "login": "tester", "client_id": "` + miner.DefaultClientID + `"}`))
		case strings.HasSuffix(request.URL.Path, "/revoke"):
			_ = request.ParseForm()

			r.mu.Lock()
			r.revoked = append(r.revoked, request.Form.Get("token"))
			r.mu.Unlock()

			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(server.Close)

	return server
}

func (r *revoker) tokens() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.revoked...)
}

// TestSigningOutRevokesTheTokenAtTwitch checks the rule that ends a session: a
// token that outlives its row still works, so a sign-out hands it back to Twitch
// before the row goes.
func TestSigningOutRevokesTheTokenAtTwitch(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner

	recorder := &revoker{}
	server := recorder.server(t)

	service.SetLoginClientFactory(func(token, deviceID string) *miner.Client {
		login := miner.NewClient(token, miner.ClientOptions{DeviceID: deviceID})
		login.ValidateURL = server.URL + "/validate"
		login.RevokeURL = server.URL + "/revoke"

		return login
	})
	t.Cleanup(func() { service.SetLoginClientFactory(nil) })

	client.PostJSON("/api/sign-in", map[string]any{"token": testToken}).AssertOK()
	client.PostJSON("/api/logout", map[string]any{}).AssertOK()

	if got := recorder.tokens(); len(got) != 1 || got[0] != testToken {
		t.Fatalf("revoked = %v, want the signed-out token", got)
	}
}

// TestNoLogLineEverCarriesAToken checks the credential rule on the paths a
// sign-in and a sign-out write to: the token the person pasted, and the token
// inside an address Twitch redirected to, never reach either stream.
func TestNoLogLineEverCarriesAToken(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	service := services.From(ctx).Miner
	id := defaultAccountID(t, client)

	recorder := &revoker{}
	server := recorder.server(t)

	service.SetLoginClientFactory(func(token, deviceID string) *miner.Client {
		login := miner.NewClient(token, miner.ClientOptions{DeviceID: deviceID})
		login.ValidateURL = server.URL + "/validate"
		login.RevokeURL = server.URL + "/revoke"

		return login
	})
	t.Cleanup(func() { service.SetLoginClientFactory(nil) })

	// The address form is the one a person copies out of the browser, so it
	// carries the token in a fragment rather than as the whole text.
	client.PostJSON("/api/sign-in", map[string]any{"token": testSignIn}).AssertOK()
	client.PostJSON("/api/logout", map[string]any{}).AssertOK()

	if got := systemLines(t, service) + accountLines(t, service, id); strings.Contains(got, testToken) {
		t.Fatalf("a token reached the log:\n%s", got)
	}
}
