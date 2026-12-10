package main

// A tear model of the account list: every account action the interface offers,
// in any order, with two actions allowed to overlap.
//
// This model keeps no oracle. The list the app reports is the whole truth about
// accounts, and the rules it must obey are rules about that list rather than
// about a history: at most one account carries the default flag, names are
// unique, and the interface still opens when accounts exist.

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// accountsID is the name tear reports an account failure under.
const accountsID = "account-list"

// accountAction is one call the test can make: add an account by name, or
// delete one by the rule it names.
type accountAction struct {
	Op   string `json:"op"`
	Name string `json:"name,omitempty"`
	// Which names the account to delete: "default" or "first" or "last".
	Which string `json:"which,omitempty"`
}

// account is one row of the list the app reports.
type account struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// accountsTest is one trial of the account list.
type accountsTest struct {
	app *apiApp
}

func newAccountsTest() *accountsTest {
	return &accountsTest{app: newAPIApp()}
}

func (t *accountsTest) infos() []any {
	return []any{
		map[string]any{
			"id":          accountsID,
			"description": "create and delete accounts, two calls at a time",
			"maxSteps":    12,
			"hosts":       []string{hostName},
			"concurrency": 2,
		},
	}
}

// open boots the app. A fresh install seeds one account, so the trial starts
// with exactly the state the interface shows a new install.
func (t *accountsTest) open(_ *string) error {
	if err := t.app.boot(); err != nil {
		return err
	}

	_, err := t.list()

	return err
}

// list reads the accounts.
func (t *accountsTest) list() ([]account, error) {
	status, body := t.app.request(http.MethodGet, "/api/accounts", nil)
	if status != http.StatusOK {
		return nil, fmt.Errorf("GET /api/accounts answered %d: %s", status, body)
	}

	var answered struct {
		Accounts []account `json:"accounts"`
	}

	if err := decode(body, &answered); err != nil {
		return nil, fmt.Errorf("the account list is not JSON: %w", err)
	}

	return answered.Accounts, nil
}

// choices offers the account actions: adding a name from the small set this
// trial uses, which makes a duplicate likely, and deleting by each rule.
func (t *accountsTest) choices() []any {
	choices := []any{}

	for _, name := range []string{testAccountName, "Second", "Second"} {
		choices = append(choices, map[string]any{"action": accountAction{Op: "create", Name: name}})
	}

	for _, which := range []string{"default", "first", "last"} {
		choices = append(choices, map[string]any{"action": accountAction{Op: "delete", Which: which}})
	}

	return choices
}

// act performs one account action. A refusal the app documents is an answer,
// not a failure: a duplicate name is a 422 and a missing account a 404.
func (t *accountsTest) act(id uint64, raw json.RawMessage, _ int) *reply {
	var want accountAction
	if err := json.Unmarshal(raw, &want); err != nil {
		return newReply(id).failed("action", "the action is not one this test knows: %v", err)
	}

	status, body, err := t.perform(want)
	if err != nil {
		return newReply(id).failed("accounts-readable", "%s", err.Error())
	}

	return newReply(id).
		withResult(answer{Status: status, Body: publicBody(body)}).
		withState(t.state())
}

func (t *accountsTest) perform(want accountAction) (int, []byte, error) {
	switch want.Op {
	case "create":
		status, body := t.app.request(http.MethodPost, "/api/accounts", map[string]any{"name": want.Name})

		return status, body, nil
	case "delete":
		list, err := t.list()
		if err != nil {
			return 0, nil, err
		}

		target, ok := pick(list, want.Which)
		if !ok {
			// Nothing to delete is a valid state, not a failure: zero accounts
			// is what a person who deletes all of them has.
			return http.StatusOK, []byte(`{"ok":true}`), nil
		}

		status, body := t.app.request(http.MethodDelete, fmt.Sprintf("/api/accounts/%d", target), nil)

		return status, body, nil
	}

	return 0, nil, fmt.Errorf("unknown op %q", want.Op)
}

// pick names the account one delete rule selects.
func pick(list []account, which string) (int64, bool) {
	if len(list) == 0 {
		return 0, false
	}

	switch which {
	case "default":
		for _, candidate := range list {
			if candidate.Default {
				return candidate.ID, true
			}
		}

		return 0, false
	case "last":
		return list[len(list)-1].ID, true
	}

	return list[0].ID, true
}

// check reads the list and holds it to the rules the account list must always
// obey.
func (t *accountsTest) check(id uint64) *reply {
	list, err := t.list()
	if err != nil {
		return newReply(id).failed("accounts-readable", "%s", err.Error())
	}

	reply := newReply(id).withState(list)

	defaults := 0

	for _, candidate := range list {
		if candidate.Default {
			defaults++
		}
	}

	if defaults > 1 {
		return reply.failed("one-default", "%d accounts carry the default flag: %v", defaults, list)
	}

	if len(list) > 0 && defaults == 0 {
		return reply.failed("some-default", "no account carries the default flag, so the interface has nothing to open: %v", list)
	}

	seen := map[string]bool{}

	for _, candidate := range list {
		if seen[candidate.Name] {
			return reply.failed("names-unique", "two accounts are named %q: %v", candidate.Name, list)
		}

		seen[candidate.Name] = true
	}

	// The interface reads the default account on every page, so a list with
	// accounts must answer for it.
	if len(list) > 0 {
		if status, body := t.app.request(http.MethodGet, "/api/settings", nil); status != http.StatusOK {
			return reply.failed("default-resolves", "GET /api/settings answered %d with %d accounts: %s", status, len(list), body)
		}
	}

	return reply
}

func (t *accountsTest) state() any {
	list, err := t.list()
	if err != nil {
		return nil
	}

	return list
}

func (t *accountsTest) close() {
	t.app.stop()
}
