package main

// A tear model of a full settings write overlapping a settings read. Saving
// every field writes the rows one at a time, and a read runs outside the save's
// lock: the answer must be one whole profile, never a mix of old shared rows
// and new account rows.
//
// The model keeps no history. It writes one of two complete profiles and holds
// every read to one of them.

import (
	"encoding/json"
	"fmt"
	"net/http"
)

const settingsSnapshotID = "settings-snapshot"

type settingsProfile struct {
	PriorityMode string   `json:"priority_mode"`
	PriorityOnly bool     `json:"priority_only"`
	Priority     []string `json:"priority"`
	Exclude      []string `json:"exclude"`
	Badges       bool     `json:"enable_badges_emotes"`
	DropsCheck   bool     `json:"available_drops_check"`
	Quality      int      `json:"connection_quality"`
	Refresh      int      `json:"refresh_interval"`
	Proxy        string   `json:"proxy"`
	Language     string   `json:"language"`
}

var (
	profileA = settingsProfile{
		PriorityMode: "ending_soonest",
		PriorityOnly: false,
		Priority:     []string{"Game A"},
		Exclude:      []string{"Game X"},
		Badges:       false,
		DropsCheck:   false,
		Quality:      2,
		Refresh:      30,
		Proxy:        "http://127.0.0.1:1111",
		Language:     "en",
	}
	profileB = settingsProfile{
		PriorityMode: "low_availability",
		PriorityOnly: true,
		Priority:     []string{"Game B", "Game C"},
		Exclude:      []string{"Game Y"},
		Badges:       true,
		DropsCheck:   true,
		Quality:      5,
		Refresh:      240,
		Proxy:        "socks5://127.0.0.1:2222",
		Language:     "zh-CN",
	}
)

func (p settingsProfile) matches(other settingsProfile) bool {
	return p.PriorityMode == other.PriorityMode &&
		p.PriorityOnly == other.PriorityOnly &&
		equalStrings(p.Priority, other.Priority) &&
		equalStrings(p.Exclude, other.Exclude) &&
		p.Badges == other.Badges &&
		p.DropsCheck == other.DropsCheck &&
		p.Quality == other.Quality &&
		p.Refresh == other.Refresh &&
		p.Proxy == other.Proxy &&
		p.Language == other.Language
}

type settingsSnapshotAction struct {
	Op string `json:"op"`
}

type settingsSnapshotTest struct {
	app *apiApp
}

func newSettingsSnapshotTest() *settingsSnapshotTest {
	return &settingsSnapshotTest{app: newAPIApp()}
}

func (t *settingsSnapshotTest) infos() []any {
	return []any{
		map[string]any{
			"id":          settingsSnapshotID,
			"description": "a full settings write overlapping a settings read",
			"maxSteps":    16,
			"hosts":       []string{hostName},
			"concurrency": 2,
		},
	}
}

func (t *settingsSnapshotTest) open(_ *string) error {
	if err := t.app.boot(); err != nil {
		return err
	}

	status, body := t.app.request(http.MethodPut, "/api/settings", profileA)
	if status != http.StatusOK {
		return fmt.Errorf("writing profile A answered %d: %s", status, body)
	}

	return nil
}

func (t *settingsSnapshotTest) choices() []any {
	return []any{
		map[string]any{"action": settingsSnapshotAction{Op: "a"}},
		map[string]any{"action": settingsSnapshotAction{Op: "b"}},
		map[string]any{"action": settingsSnapshotAction{Op: "read"}},
	}
}

func (t *settingsSnapshotTest) act(id uint64, raw json.RawMessage, _ int) *reply {
	var want settingsSnapshotAction
	if err := json.Unmarshal(raw, &want); err != nil {
		return newReply(id).failed("action", "the action is not one this test knows: %v", err)
	}

	switch want.Op {
	case "a", "b":
		target := profileA
		if want.Op == "b" {
			target = profileB
		}

		status, body := t.app.request(http.MethodPut, "/api/settings", target)
		reply := newReply(id).withResult(answer{Status: status, Body: body})

		if status != http.StatusOK {
			return reply.failed("write-accepted", "PUT /api/settings answered %d: %s", status, body)
		}

		var saved settingsProfile
		if err := json.Unmarshal(body, &saved); err != nil {
			return reply.failed("write-readable", "the settings answer is not JSON: %v", err)
		}

		if !saved.matches(target) {
			return reply.failed("write-saved", "the write answered %+v, want %+v", saved, target)
		}

		return reply
	case "read":
		status, body := t.app.request(http.MethodGet, "/api/settings", nil)
		reply := newReply(id).withResult(answer{Status: status, Body: body})

		if status != http.StatusOK {
			return reply.failed("settings-readable", "GET /api/settings answered %d: %s", status, body)
		}

		var stored settingsProfile
		if err := json.Unmarshal(body, &stored); err != nil {
			return reply.failed("settings-readable", "the settings are not JSON: %v", err)
		}

		if !stored.matches(profileA) && !stored.matches(profileB) {
			return reply.failed("settings-consistent",
				"the settings mixed two profiles: %+v", stored)
		}

		return reply
	}

	return newReply(id).failed("action", "unknown op %q", want.Op)
}

func (t *settingsSnapshotTest) check(id uint64) *reply {
	return newReply(id).withState(t.state())
}

func (t *settingsSnapshotTest) state() any {
	return map[string]any{}
}

func (t *settingsSnapshotTest) close() {
	t.app.stop()
}
