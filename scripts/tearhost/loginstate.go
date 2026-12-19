package main

// A tear model of the stored Twitch token and the engine that uses it. A
// sign-in, a reload and a sign-out each change both, and two calls at once
// must still leave the engine signed in as the account the stored token names.
//
// The model keeps no history: it compares what the database stores with the
// login the engine reports.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

const loginStateID = "login-state"

type loginAction struct {
	Op string `json:"op"`
}

type loginStateTest struct {
	app    *apiApp
	twitch *fakeTwitch
}

func newLoginStateTest() *loginStateTest {
	return &loginStateTest{app: newAPIApp()}
}

func (t *loginStateTest) infos() []any {
	return []any{
		map[string]any{
			"id":          loginStateID,
			"description": "sign-in, reload and logout leave the stored token and engine login together",
			"maxSteps":    12,
			"hosts":       []string{hostName},
			"concurrency": 2,
		},
	}
}

func (t *loginStateTest) open(_ *string) error {
	if err := t.app.boot(); err != nil {
		return err
	}

	t.twitch = newFakeTwitch(map[string]fakeIdentity{
		tokenAlice: {UserID: "1", Login: "alice"},
		tokenBob:   {UserID: "2", Login: "bob"},
	})
	t.app.miner().SetLoginClientFactory(t.twitch.factory)

	// A proxy that refuses at once keeps the engine's websocket attempt off
	// the network; the fake login client does not use it.
	status, body := t.app.request(http.MethodPut, "/api/settings", map[string]any{
		"proxy": "http://localhost:1",
	})
	if status != http.StatusOK {
		return fmt.Errorf("setting the proxy answered %d: %s", status, body)
	}

	status, body = t.app.request(http.MethodPost, "/api/sign-in", map[string]any{"token": tokenAlice})
	if status != http.StatusOK {
		return fmt.Errorf("the first sign-in answered %d: %s", status, body)
	}

	return nil
}

func (t *loginStateTest) choices() []any {
	return []any{
		map[string]any{"action": loginAction{Op: "signin-a"}},
		map[string]any{"action": loginAction{Op: "signin-b"}},
		map[string]any{"action": loginAction{Op: "reload"}},
		map[string]any{"action": loginAction{Op: "logout"}},
	}
}

func (t *loginStateTest) act(id uint64, raw json.RawMessage, _ int) *reply {
	var want loginAction
	if err := json.Unmarshal(raw, &want); err != nil {
		return newReply(id).failed("action", "the action is not one this test knows: %v", err)
	}

	var method, path string
	var body any

	switch want.Op {
	case "signin-a":
		method, path, body = http.MethodPost, "/api/sign-in", map[string]any{"token": tokenAlice}
	case "signin-b":
		method, path, body = http.MethodPost, "/api/sign-in", map[string]any{"token": tokenBob}
	case "reload":
		method, path, body = http.MethodPost, "/api/miner/refresh", map[string]any{}
	case "logout":
		method, path, body = http.MethodPost, "/api/logout", map[string]any{}
	default:
		return newReply(id).failed("action", "unknown op %q", want.Op)
	}

	status, response := t.app.request(method, path, body)
	return newReply(id).withResult(answer{Status: status, Body: publicBody(response)})
}

type loginStatus struct {
	State string `json:"state"`
	Login string `json:"login"`
}

func (t *loginStateTest) check(id uint64) *reply {
	service := t.app.miner()
	ctx := t.ctx()
	if service == nil || ctx == nil {
		return newReply(id).failed("app-open", "the application is not open")
	}

	account, err := service.DefaultAccountID(ctx)
	if err != nil {
		return newReply(id).failed("account-readable", "DefaultAccountID() error = %v", err)
	}

	token, ok, err := service.StoredToken(ctx, account)
	if err != nil {
		return newReply(id).failed("token-readable", "StoredToken() error = %v", err)
	}

	status, body := t.app.request(http.MethodGet, "/api/status", nil)
	if status != http.StatusOK {
		return newReply(id).failed("status-readable", "GET /api/status answered %d: %s", status, body)
	}

	var got loginStatus
	if err := json.Unmarshal(body, &got); err != nil {
		return newReply(id).failed("status-readable", "the status is not JSON: %v", err)
	}

	reply := newReply(id).withState(map[string]any{
		"stored": ok && token != "",
		"login":  got.Login,
		"state":  got.State,
	})

	if ok && token != "" {
		want := ""
		switch token {
		case tokenAlice:
			want = "alice"
		case tokenBob:
			want = "bob"
		}

		if want != "" && got.Login != want {
			return reply.failed("engine-matches-stored-login",
				"the database stores the %s token but the engine says login %q", want, got.Login)
		}

		return reply
	}

	if got.Login != "" || got.State != "logged_out" {
		return reply.failed("engine-logged-out-with-no-token",
			"no token is stored but the engine says login %q state %q", got.Login, got.State)
	}

	return reply
}

func (t *loginStateTest) ctx() context.Context {
	t.app.mu.Lock()
	app := t.app.app
	t.app.mu.Unlock()
	if app == nil {
		return nil
	}

	return app.Context(context.Background())
}

func (t *loginStateTest) state() any { return map[string]any{} }

func (t *loginStateTest) close() {
	t.app.quietEngines()
	t.app.stop()
	t.twitch.close()
}
