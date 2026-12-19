package main

// A tear model of the two miner switch endpoints. Starting and stopping an
// account are each a stored flag, an engine flag and a running loop, and two
// calls at once can interleave them: the status must always say either
// "running and not stopped" or "stopped and not running".
//
// The model tracks no history. It reads the status the interface reads and
// holds it to that one rule.

import (
	"encoding/json"
	"fmt"
	"net/http"
)

const minerRunID = "miner-switch"

type minerRunAction struct {
	Op string `json:"op"`
}

type minerRunTest struct {
	app *apiApp
}

func newMinerRunTest() *minerRunTest {
	return &minerRunTest{app: newAPIApp()}
}

func (t *minerRunTest) infos() []any {
	return []any{
		map[string]any{
			"id":          minerRunID,
			"description": "start and stop one account, two calls at a time",
			"maxSteps":    12,
			"hosts":       []string{hostName},
			"concurrency": 2,
		},
	}
}

func (t *minerRunTest) open(_ *string) error {
	if err := t.app.boot(); err != nil {
		return err
	}

	status, body := t.app.request(http.MethodPost, "/api/miner/start", map[string]any{})
	if status != http.StatusOK {
		return fmt.Errorf("POST /api/miner/start answered %d: %s", status, body)
	}

	return nil
}

func (t *minerRunTest) choices() []any {
	return []any{
		map[string]any{"action": minerRunAction{Op: "start"}},
		map[string]any{"action": minerRunAction{Op: "stop"}},
	}
}

func (t *minerRunTest) act(id uint64, raw json.RawMessage, _ int) *reply {
	var want minerRunAction
	if err := json.Unmarshal(raw, &want); err != nil {
		return newReply(id).failed("action", "the action is not one this test knows: %v", err)
	}

	if want.Op != "start" && want.Op != "stop" {
		return newReply(id).failed("action", "unknown op %q", want.Op)
	}

	status, body := t.app.request(http.MethodPost, "/api/miner/"+want.Op, map[string]any{})

	return newReply(id).withResult(answer{Status: status, Body: body})
}

type minerRunStatus struct {
	Running bool   `json:"running"`
	Stopped bool   `json:"stopped"`
	State   string `json:"state"`
}

func (t *minerRunTest) check(id uint64) *reply {
	status, body := t.app.request(http.MethodGet, "/api/status", nil)
	if status != http.StatusOK {
		return newReply(id).failed("status-readable", "GET /api/status answered %d: %s", status, body)
	}

	var got minerRunStatus
	if err := json.Unmarshal(body, &got); err != nil {
		return newReply(id).failed("status-readable", "the status is not JSON: %v", err)
	}

	reply := newReply(id).withState(got)

	if got.Running == got.Stopped {
		return reply.failed("running-and-stopped-disagree",
			"running=%v stopped=%v state=%q after start and stop", got.Running, got.Stopped, got.State)
	}

	if got.Stopped && got.State != "stopped" {
		return reply.failed("stopped-state",
			"stopped=%v but state=%q", got.Stopped, got.State)
	}

	return reply
}

func (t *minerRunTest) state() any {
	status, body := t.app.request(http.MethodGet, "/api/status", nil)
	if status != http.StatusOK {
		return nil
	}

	var got minerRunStatus
	if err := json.Unmarshal(body, &got); err != nil {
		return nil
	}

	return got
}

func (t *minerRunTest) close() {
	t.app.stopMiner()
	t.app.stop()
}
