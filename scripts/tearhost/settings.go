package main

// One tear model of this application, driven through its own JSON API.
//
// The test hunts a lost update in `PUT /api/settings`. The handler reads the
// stored settings, applies the keys the body names, and writes all of them
// back, so two partial writes that overlap can each overwrite the other's
// field. Two browser tabs, or the language an interface page saves by itself
// beside a save on the settings page, are enough to reach it.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
)

// settingsID is the name tear reports a settings failure under.
const settingsID = "settings-merge"

// testAccountName is the account this test creates, and the name the account
// model offers as a duplicate.
const testAccountName = "Tear"

// settings is the part of the stored settings this test writes and then
// checks. One field per action, so a write that loses another field's value
// names the loser.
type settings struct {
	Priority []string `json:"priority"`
	Exclude  []string `json:"exclude"`
	Quality  int      `json:"connection_quality"`
	Language string   `json:"language"`
}

// settingsRef is the test's oracle: the value every field it wrote must still
// show. It is the only oracle this model keeps, because the app reports the
// value it holds now and never the history a lost update needs.
type settingsRef struct {
	Settings settings `json:"settings"`
	// BadWrites names the writes the app answered with a server error, so a
	// failure of that kind is never reported as a lost update.
	BadWrites []string `json:"bad_writes"`
}

// settingsAction is one request the test can make.
type settingsAction struct {
	Op     string   `json:"op"`
	Values []string `json:"values,omitempty"`
	Value  int      `json:"value,omitempty"`
	Text   string   `json:"text,omitempty"`
}

// settingsTest is the app plus the oracle for one trial.
type settingsTest struct {
	app     *apiApp
	mu      sync.Mutex
	account int64
	ref     settingsRef
}

func newSettingsTest() *settingsTest {
	return &settingsTest{app: newAPIApp(), ref: settingsRef{}}
}

// infos lists the tests this model serves.
func (t *settingsTest) infos() []any {
	return []any{
		map[string]any{
			"id":          settingsID,
			"description": "two overlapping partial settings writes, one lost field",
			"maxSteps":    12,
			"hosts":       []string{hostName},
			// A step may run two actions at once: two calls overlapping is the
			// whole risk this test looks for.
			"concurrency": 2,
		},
	}
}

// open boots a fresh application on a database of its own and creates the one
// account every request is scoped to.
func (t *settingsTest) open(_ *string) error {
	t.ref = settingsRef{Settings: settings{Priority: []string{}, Exclude: []string{}}}

	if err := t.app.boot(); err != nil {
		return err
	}

	status, body := t.app.request(http.MethodPost, "/api/accounts", map[string]any{"name": testAccountName})
	if status != http.StatusCreated {
		return fmt.Errorf("creating the account answered %d: %s", status, body)
	}

	var created struct {
		ID int64 `json:"id"`
	}

	if err := decode(body, &created); err != nil {
		return fmt.Errorf("reading the created account: %w", err)
	}

	t.account = created.ID

	// The oracle starts from what the app actually stores, so a default this
	// test never wrote is never reported as a lost update.
	status, body = t.app.request(http.MethodGet, t.settingsPath(), nil)
	if status != http.StatusOK {
		return fmt.Errorf("reading the settings answered %d: %s", status, body)
	}

	var stored settings
	if err := decode(body, &stored); err != nil {
		return fmt.Errorf("reading the settings: %w", err)
	}

	t.ref.Settings = stored

	return nil
}

// settingsPath scopes a settings call to the account this trial created.
func (t *settingsTest) settingsPath() string {
	return fmt.Sprintf("/api/settings?account=%d", t.account)
}

// choices offers the actions this test has: one field each, always set to the
// same value, so two actions of one round never write different values to the
// same field. A field the app loses is then a lost update and not a question
// of which of two writes arrived last.
func (t *settingsTest) choices() []any {
	return []any{
		map[string]any{"action": settingsAction{Op: "priority", Values: []string{"Game A"}}},
		map[string]any{"action": settingsAction{Op: "exclude", Values: []string{"Game X"}}},
		map[string]any{"action": settingsAction{Op: "quality", Value: 6}},
		map[string]any{"action": settingsAction{Op: "language", Text: "zh-CN"}},
	}
}

// act performs one action on the app and records what it wrote in the oracle.
func (t *settingsTest) act(id uint64, raw json.RawMessage, _ int) *reply {
	var want settingsAction
	if err := json.Unmarshal(raw, &want); err != nil {
		return newReply(id).failed("action", "the action is not one this test knows: %v", err)
	}

	body, name, applied, err := want.body()
	if err != nil {
		return newReply(id).failed("action", "%s", err.Error())
	}

	status, response := t.app.request(http.MethodPut, t.settingsPath(), body)

	t.mu.Lock()
	if status >= http.StatusInternalServerError {
		t.ref.BadWrites = append(t.ref.BadWrites, fmt.Sprintf("%s answered %d", name, status))
	}

	if status == http.StatusOK {
		applied(&t.ref.Settings)
	}

	state := t.ref
	t.mu.Unlock()

	return newReply(id).
		withResult(answer{Status: status, Body: json.RawMessage(response)}).
		withState(state)
}

// body builds the partial body one action sends and the oracle change it
// makes.
func (a settingsAction) body() (map[string]any, string, func(*settings), error) {
	switch a.Op {
	case "priority":
		return map[string]any{"priority": a.Values}, "priority", func(s *settings) {
			s.Priority = a.Values
		}, nil
	case "exclude":
		return map[string]any{"exclude": a.Values}, "exclude", func(s *settings) {
			s.Exclude = a.Values
		}, nil
	case "quality":
		return map[string]any{"connection_quality": a.Value}, "connection_quality", func(s *settings) {
			s.Quality = a.Value
		}, nil
	case "language":
		return map[string]any{"language": a.Text}, "language", func(s *settings) {
			s.Language = a.Text
		}, nil
	}

	return nil, "", nil, fmt.Errorf("unknown op %q", a.Op)
}

// check reads the settings back and holds the app to what the oracle says it
// wrote. An app that makes a partial write atomic passes; one that reads,
// merges and writes back without holding a lock loses the other field.
func (t *settingsTest) check(id uint64) *reply {
	t.mu.Lock()
	want := t.ref
	bad := append([]string(nil), t.ref.BadWrites...)
	t.mu.Unlock()

	status, body := t.app.request(http.MethodGet, t.settingsPath(), nil)
	if status != http.StatusOK {
		return newReply(id).failed("settings-readable", "GET /api/settings answered %d: %s", status, body)
	}

	if len(bad) > 0 {
		return newReply(id).failed("no-write-error", "a write failed: %v", bad)
	}

	var stored settings
	if err := decode(body, &stored); err != nil {
		return newReply(id).failed("settings-readable", "the settings are not JSON: %v", err)
	}

	reply := newReply(id).withState(want)

	if !equalStrings(stored.Priority, want.Settings.Priority) {
		return reply.failed("priority-survives", "priority was %v, the app stores %v", want.Settings.Priority, stored.Priority)
	}

	if !equalStrings(stored.Exclude, want.Settings.Exclude) {
		return reply.failed("exclude-survives", "exclude was %v, the app stores %v", want.Settings.Exclude, stored.Exclude)
	}

	if stored.Quality != want.Settings.Quality {
		return reply.failed("quality-survives", "connection_quality was %d, the app stores %d", want.Settings.Quality, stored.Quality)
	}

	if stored.Language != want.Settings.Language {
		return reply.failed("language-survives", "language was %q, the app stores %q", want.Settings.Language, stored.Language)
	}

	return reply
}

func (t *settingsTest) state() any {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.ref
}

func (t *settingsTest) close() {
	t.app.stop()
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}

	return true
}
