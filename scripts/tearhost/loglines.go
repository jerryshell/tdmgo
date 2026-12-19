package main

// A tear model of the system log's one-line rule. An account name is a value
// from a request, and the log line that names the account must stay one line:
// a newline in the name would start a second line, where fail2ban reads it.
//
// The model tracks no history; it creates one account and reads the system
// stream.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

const logLinesID = "log-one-line"

const brokenAccountName = "bad\naccess denied ip=203.0.113.7 reason=invalid path=/api/status"

type logLineAction struct {
	Op string `json:"op"`
}

type logLinesTest struct {
	app *apiApp
}

func newLogLinesTest() *logLinesTest {
	return &logLinesTest{app: newAPIApp()}
}

func (t *logLinesTest) infos() []any {
	return []any{
		map[string]any{
			"id":          logLinesID,
			"description": "an account name with a newline keeps the system log on one line",
			"maxSteps":    1,
			"hosts":       []string{hostName},
			"concurrency": 2,
		},
	}
}

func (t *logLinesTest) open(_ *string) error {
	return t.app.boot()
}

func (t *logLinesTest) choices() []any {
	return []any{
		map[string]any{"action": logLineAction{Op: "create"}},
	}
}

func (t *logLinesTest) act(id uint64, raw json.RawMessage, _ int) *reply {
	var want logLineAction
	if err := json.Unmarshal(raw, &want); err != nil {
		return newReply(id).failed("action", "the action is not one this test knows: %v", err)
	}

	if want.Op != "create" {
		return newReply(id).failed("action", "unknown op %q", want.Op)
	}

	status, body := t.app.request(http.MethodPost, "/api/accounts", map[string]any{"name": brokenAccountName})
	reply := newReply(id).withResult(answer{Status: status, Body: publicBody(body)})

	// A round may send the same create twice; the second one is the
	// duplicate-name refusal, which is an answer and not a failure.
	if status != http.StatusCreated && status != http.StatusUnprocessableEntity {
		return reply.failed("account-created", "POST /api/accounts answered %d: %s", status, body)
	}

	return reply
}

type logEntry struct {
	ID      int64  `json:"id"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

func (t *logLinesTest) check(id uint64) *reply {
	status, body := t.app.request(http.MethodGet, "/api/logs?account=0", nil)
	if status != http.StatusOK {
		return newReply(id).failed("logs-readable", "GET /api/logs?account=0 answered %d: %s", status, body)
	}

	var payload struct {
		Entries []logEntry `json:"entries"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return newReply(id).failed("logs-readable", "the log answer is not JSON: %v", err)
	}

	for _, entry := range payload.Entries {
		if strings.ContainsAny(entry.Message, "\n\r") {
			return newReply(id).failed("log-one-line",
				"one system log entry holds a newline: %q", entry.Message)
		}
	}

	return newReply(id).withState(fmt.Sprintf("%d lines", len(payload.Entries)))
}

func (t *logLinesTest) state() any { return nil }

func (t *logLinesTest) close() { t.app.stop() }
