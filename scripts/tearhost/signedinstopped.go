package main

// A tear model of signing in while the account is stopped. Stopping is a
// state of the engine, and a sign-in is not a start: the status must still say
// stopped until someone presses Start.
//
// The model tracks no history; it reads the status after each action.

import (
	"encoding/json"
	"fmt"
	"net/http"
)

const signInStoppedID = "signin-stopped"

type signInAction struct {
	Op string `json:"op"`
}

type signInStoppedTest struct {
	app    *apiApp
	twitch *fakeTwitch
}

func newSignInStoppedTest() *signInStoppedTest {
	return &signInStoppedTest{app: newAPIApp()}
}

func (t *signInStoppedTest) infos() []any {
	return []any{
		map[string]any{
			"id":          signInStoppedID,
			"description": "signing in while the account is stopped keeps it stopped",
			"maxSteps":    1,
			"hosts":       []string{hostName},
			"concurrency": 2,
		},
	}
}

func (t *signInStoppedTest) open(_ *string) error {
	if err := t.app.boot(); err != nil {
		return err
	}

	t.twitch = newFakeTwitch(map[string]fakeIdentity{
		tokenAlice: {UserID: "1", Login: "alice"},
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

	status, body = t.app.request(http.MethodPost, "/api/miner/stop", map[string]any{})
	if status != http.StatusOK {
		return fmt.Errorf("stopping the miner answered %d: %s", status, body)
	}

	return nil
}

func (t *signInStoppedTest) choices() []any {
	return []any{
		map[string]any{"action": signInAction{Op: "sign-in"}},
	}
}

func (t *signInStoppedTest) act(id uint64, raw json.RawMessage, _ int) *reply {
	var want signInAction
	if err := json.Unmarshal(raw, &want); err != nil {
		return newReply(id).failed("action", "the action is not one this test knows: %v", err)
	}

	if want.Op != "sign-in" {
		return newReply(id).failed("action", "unknown op %q", want.Op)
	}

	status, response := t.app.request(http.MethodPost, "/api/sign-in", map[string]any{"token": tokenAlice})
	reply := newReply(id).withResult(answer{Status: status, Body: publicBody(response)})

	if status >= http.StatusBadRequest {
		return reply.failed("action-accepted", "POST /api/sign-in answered %d: %s", status, response)
	}

	return reply
}

type signInStatus struct {
	Running bool   `json:"running"`
	Stopped bool   `json:"stopped"`
	State   string `json:"state"`
}

func (t *signInStoppedTest) check(id uint64) *reply {
	status, body := t.app.request(http.MethodGet, "/api/status", nil)
	if status != http.StatusOK {
		return newReply(id).failed("status-readable", "GET /api/status answered %d: %s", status, body)
	}

	var got signInStatus
	if err := json.Unmarshal(body, &got); err != nil {
		return newReply(id).failed("status-readable", "the status is not JSON: %v", err)
	}

	reply := newReply(id).withState(got)

	if got.Stopped && got.State != "stopped" {
		return reply.failed("stopped-state",
			"the account is stopped but its state reads %q (running=%v)", got.State, got.Running)
	}

	if got.Stopped && got.Running {
		return reply.failed("stopped-not-running",
			"the account is stopped and its mining loop still runs")
	}

	return reply
}

func (t *signInStoppedTest) state() any {
	status, body := t.app.request(http.MethodGet, "/api/status", nil)
	if status != http.StatusOK {
		return nil
	}

	var got signInStatus
	if err := json.Unmarshal(body, &got); err != nil {
		return nil
	}

	return got
}

func (t *signInStoppedTest) close() {
	t.app.quietEngines()
	t.app.stop()
	t.twitch.close()
}
