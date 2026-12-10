package main

// A tear model of the access guard: who may write, who may read the token
// list, and what a token does after it is renamed or revoked.
//
// The rules it holds the app to are the ones access control states: a guest
// reads and cannot write, only an admin reads the token list, a rename keeps a
// token's text working, a revoke stops it at once, and an install with no token
// left is open again. Two calls may run at once, which is where the first-token
// rule is decided from a read and can be handed out twice.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
)

// tokensID is the name tear reports an access failure under.
const tokensID = "access-guard"

// writeProbe is one write endpoint the model asks a caller to attempt. The
// paths are the routes in `routes/api.go`; each body is small and valid, so a
// refusal can only be the guard's and not validation's.
type writeProbe struct {
	Key    string
	Method string
	Path   string
	Body   any
}

var writeProbes = []writeProbe{
	{Key: "settings", Method: http.MethodPut, Path: "/api/settings", Body: map[string]any{"exclude": []string{"Game X"}}},
	{Key: "tokens", Method: http.MethodPost, Path: "/api/tokens", Body: map[string]any{"name": "probe", "role": "guest"}},
	{Key: "accounts", Method: http.MethodPost, Path: "/api/accounts", Body: map[string]any{"name": "probe"}},
	{Key: "miner-stop", Method: http.MethodPost, Path: "/api/miner/stop", Body: map[string]any{}},
	{Key: "logout", Method: http.MethodPost, Path: "/api/logout", Body: map[string]any{}},
	{Key: "watch", Method: http.MethodPost, Path: "/api/channels/watch", Body: map[string]any{"id": "1"}},
	{Key: "sign-in", Method: http.MethodPost, Path: "/api/sign-in", Body: map[string]any{"token": "probe"}},
}

// adminProbes are the writes an admin makes in this model. Each one is harmless
// to the trial: it changes nothing the model then reads.
var adminProbes = []string{"settings", "miner-stop", "watch"}

// tokenAction is one call the model can make.
type tokenAction struct {
	// Op is "write", "read", "create", "revoke" or "rename".
	Op string `json:"op"`
	// Target names the probe a write or a read uses.
	Target string `json:"target,omitempty"`
	// As is the caller: "admin", "guest" or "anon".
	As string `json:"as,omitempty"`
	// Role is the role a create asks for.
	Role string `json:"role,omitempty"`
	Name string `json:"name,omitempty"`
	// ID is the token a revoke or a rename names.
	ID int64 `json:"id,omitempty"`
}

// issued is one token this trial minted. The text is a credential, so it stays
// in the host and never reaches a reply or a snapshot.
type issued struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
	Live bool   `json:"live"`

	text string
}

// tokensRef is what a failure report shows: the tokens, and how often the app
// answered a create as the first token.
type tokensRef struct {
	Tokens []issued `json:"tokens"`
	// Bootstraps counts the creates the app answered as the first token.
	Bootstraps int `json:"bootstraps"`
	// Generation counts the open periods: it moves on each time the last token
	// is revoked. One create per open period can be the first token, and a
	// second one means two callers were told they closed an open miner.
	Generation int `json:"generation"`
}

// tokensTest is one trial of the access guard.
type tokensTest struct {
	app *apiApp
	mu  sync.Mutex
	ref tokensRef
	// first counts the first-token answers of each open period.
	first map[int]int
}

func newTokensTest() *tokensTest {
	return &tokensTest{app: newAPIApp(), ref: tokensRef{Tokens: []issued{}}, first: map[int]int{}}
}

func (t *tokensTest) infos() []any {
	return []any{
		map[string]any{
			"id":          tokensID,
			"description": "who may write, who may read tokens, and what a rename or a revoke leaves",
			"maxSteps":    14,
			"hosts":       []string{hostName},
			"concurrency": 2,
		},
	}
}

// open boots the app. A fresh install has no access token, so it is open.
func (t *tokensTest) open(_ *string) error {
	t.ref = tokensRef{Tokens: []issued{}}
	t.first = map[int]int{}

	return t.app.boot()
}

// text is the token text for a role, or "" when the trial holds none. It is
// how a call names the caller it makes.
func (t *tokensTest) text(as string) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if as == "" || as == "anon" {
		return "", true
	}

	for _, token := range t.ref.Tokens {
		if token.Live && token.Role == as {
			return token.text, true
		}
	}

	return "", false
}

// live returns the tokens this trial has not revoked.
func (t *tokensTest) live() []issued {
	t.mu.Lock()
	defer t.mu.Unlock()

	out := []issued{}

	for _, token := range t.ref.Tokens {
		if token.Live {
			out = append(out, token)
		}
	}

	return out
}

// liveBearer reports whether a text still belongs to a live token. A round may
// revoke the token a call was made with, and the answer then is a 401 for an
// unknown caller rather than a rule about a role.
func (t *tokensTest) liveBearer(bearer string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	for _, token := range t.ref.Tokens {
		if token.Live && token.text == bearer {
			return true
		}
	}

	return false
}

// apiBudget is the app's own allowance: one client address may call the JSON API
// 120 times a minute. A trial must stay under it, because a 429 would hide the
// answer this model asked for.
const apiBudget = 120

// probeTokens names the tokens a check reads with: the newest live token of
// each role and the newest revoked one. Probing every token the trial ever
// minted would spend the API allowance and answer 429 instead.
func (t *tokensTest) probeTokens() []issued {
	t.mu.Lock()
	defer t.mu.Unlock()

	var admin, guest, revoked *issued

	for index, token := range t.ref.Tokens {
		candidate := &t.ref.Tokens[index]

		switch {
		case !token.Live:
			revoked = candidate
		case token.Role == "admin":
			admin = candidate
		default:
			guest = candidate
		}
	}

	out := []issued{}

	for _, token := range []*issued{admin, guest, revoked} {
		if token != nil {
			out = append(out, *token)
		}
	}

	return out
}

// overBudget reports the answer that says the trial asked too often, so a
// failure is never reported as a rule the app broke.
func overBudget(reply *reply, status int, what string) *reply {
	if status != http.StatusTooManyRequests {
		return reply
	}

	return reply.failed("api-budget", "the trial spent the API allowance: %s answered 429", what)
}

// gone reports whether the answer refuses an unknown caller whose token a step
// just revoked. A round may revoke the token a call was made with, and that 401
// says nothing about who the caller was.
func (t *tokensTest) gone(status int, bearer string) bool {
	return status == http.StatusUnauthorized && !t.liveBearer(bearer)
}

// refused reports whether an answer refuses a guest. The guard's own refusal is
// the 403 that follows from the role; a 401 counts only for a caller whose token
// is gone.
func (t *tokensTest) refused(status int, bearer string) bool {
	return status == http.StatusForbidden || t.gone(status, bearer)
}

// choices offers the calls this trial can make now. A caller the trial holds no
// token for cannot make one, so it is not offered.
func (t *tokensTest) choices() []any {
	choices := []any{
		// A caller with no token is offered even while access is on: the app
		// must refuse it, and that refusal is worth seeing.
		map[string]any{"action": tokenAction{Op: "create", As: "anon", Role: "guest", Name: "first"}},
	}

	live := t.live()

	// A guest needs a token too, and only an admin mints one, so a guest's
	// probes are offered once an admin exists.
	if _, ok := t.text("admin"); ok {
		// A guest tries every write endpoint. A hole here is a guest who can
		// change the miner.
		for _, candidate := range writeProbes {
			choices = append(choices, map[string]any{
				"action": tokenAction{Op: "write", Target: candidate.Key, As: "guest"},
			})
		}

		for _, key := range adminProbes {
			choices = append(choices, map[string]any{
				"action": tokenAction{Op: "write", Target: key, As: "admin"},
			})
		}

		choices = append(choices,
			map[string]any{"action": tokenAction{Op: "read", Target: "tokens", As: "admin"}},
			map[string]any{"action": tokenAction{Op: "create", As: "admin", Role: "admin", Name: "admin"}},
			map[string]any{"action": tokenAction{Op: "create", As: "admin", Role: "guest", Name: "guest"}},
			map[string]any{"action": tokenAction{Op: "create", As: "guest", Role: "admin", Name: "sneaky"}},
		)

		for _, token := range live {
			choices = append(choices,
				map[string]any{"action": tokenAction{Op: "revoke", As: "admin", ID: token.ID}},
				map[string]any{"action": tokenAction{Op: "rename", As: "admin", ID: token.ID, Name: "renamed"}},
			)
		}
	}

	if _, ok := t.text("guest"); ok {
		choices = append(choices,
			map[string]any{"action": tokenAction{Op: "read", Target: "settings", As: "guest"}},
			map[string]any{"action": tokenAction{Op: "read", Target: "tokens", As: "guest"}},
		)

		for _, token := range live {
			choices = append(choices, map[string]any{
				"action": tokenAction{Op: "revoke", As: "guest", ID: token.ID},
			})
		}
	}

	return choices
}

// act performs one call and holds the app to the rule that call must obey.
func (t *tokensTest) act(id uint64, raw json.RawMessage, width int) *reply {
	var want tokenAction
	if err := json.Unmarshal(raw, &want); err != nil {
		return newReply(id).failed("action", "the action is not one this test knows: %v", err)
	}

	bearer, ok := t.text(want.As)
	if !ok {
		// The caller the action names is gone: a round revoked it. Nothing to
		// say about a call that could not be made.
		return newReply(id).withResult(answer{Status: 0, Body: []byte(`{"skipped":true}`)}).withState(t.state())
	}

	switch want.Op {
	case "write":
		return t.write(id, want, bearer)
	case "read":
		return t.read(id, want, bearer)
	case "create":
		return t.create(id, want, bearer, width)
	case "revoke", "rename":
		return t.change(id, want, bearer)
	}

	return newReply(id).failed("action", "unknown op %q", want.Op)
}

// probe returns the call one write probe names.
func probe(key, bearer string) (call, bool) {
	for _, candidate := range writeProbes {
		if candidate.Key == key {
			return call{Method: candidate.Method, Path: candidate.Path, Body: candidate.Body, Bearer: bearer}, true
		}
	}

	return call{}, false
}

// write attempts one write endpoint as the caller it names.
func (t *tokensTest) write(id uint64, want tokenAction, bearer string) *reply {
	call, ok := probe(want.Target, bearer)
	if !ok {
		return newReply(id).failed("action", "unknown write probe %q", want.Target)
	}

	res := t.app.do(call)
	reply := newReply(id).withResult(answer{Status: res.Status, Body: publicBody(res.Body)}).withState(t.state())

	if over := overBudget(reply, res.Status, want.Target); over != reply {
		return over
	}

	switch want.As {
	case "guest":
		// A guest's write is refused before it reaches the handler, so the
		// answer is the guard's 403 and never a validation error.
		if !t.refused(res.Status, bearer) {
			return reply.failed("guest-refused-"+want.Target,
				"a guest wrote %s and the app answered %d: %s", want.Target, res.Status, res.Body)
		}
	case "admin":
		if !t.gone(res.Status, bearer) && t.refused(res.Status, bearer) {
			return reply.failed("admin-accepted-"+want.Target,
				"an admin wrote %s and the app refused with %d: %s", want.Target, res.Status, res.Body)
		}
	}

	return reply
}

// read performs one read as the caller it names.
func (t *tokensTest) read(id uint64, want tokenAction, bearer string) *reply {
	path := "/api/settings"

	if want.Target == "tokens" {
		path = "/api/tokens"
	}

	res := t.app.do(call{Method: http.MethodGet, Path: path, Bearer: bearer})
	reply := newReply(id).withResult(answer{Status: res.Status, Body: publicBody(res.Body)}).withState(t.state())

	if want.Target == "tokens" {
		// The list carries every token's text, so reading it is the same as
		// taking over the install.
		if want.As == "guest" && !t.refused(res.Status, bearer) {
			return reply.failed("guest-reads-no-token-list", "a guest read /api/tokens and the app answered %d", res.Status)
		}

		if want.As == "admin" && res.Status != http.StatusOK && !t.gone(res.Status, bearer) {
			return reply.failed("admin-reads-token-list", "an admin read /api/tokens and the app answered %d: %s", res.Status, res.Body)
		}

		return reply
	}

	if res.Status != http.StatusOK && !(want.As == "guest" && t.refused(res.Status, bearer)) {
		return reply.failed("read-allowed-"+want.As, "%s read /api/settings and the app answered %d: %s", want.As, res.Status, res.Body)
	}

	return reply
}

// create mints a token and holds the app to the role it answered with.
func (t *tokensTest) create(id uint64, want tokenAction, bearer string, width int) *reply {
	res := t.app.do(call{
		Method: http.MethodPost,
		Path:   "/api/tokens",
		Body:   map[string]any{"name": want.Name, "role": want.Role},
		Bearer: bearer,
	})

	reply := newReply(id).withResult(answer{Status: res.Status, Body: publicBody(res.Body)}).withState(t.state())

	switch want.As {
	case "guest":
		if !t.refused(res.Status, bearer) {
			return reply.failed("guest-cannot-create",
				"a guest minted a token and the app answered %d: %s", res.Status, res.Body)
		}

		return reply
	case "anon":
		// With a token stored, a caller with none is refused. With none stored
		// the miner is open, and the caller becomes the admin. A step of two
		// calls decides this inside the app, so its outcome is checked below
		// rather than predicted here.
		if width == 1 && len(t.live()) > 0 && res.Status != http.StatusUnauthorized {
			return reply.failed("anon-cannot-create",
				"a caller with no token minted one while access is on and the app answered %d: %s", res.Status, res.Body)
		}
	}

	if res.Status != http.StatusCreated {
		if want.As == "admin" && !t.gone(res.Status, bearer) {
			return reply.failed("admin-can-create", "an admin minted a token and the app answered %d: %s", res.Status, res.Body)
		}

		return reply
	}

	var body struct {
		Token     issued `json:"token"`
		Text      string `json:"text"`
		Bootstrap bool   `json:"bootstrap"`
	}

	if err := decode(res.Body, &body); err != nil {
		return reply.failed("create-readable", "the created token is not JSON: %v", err)
	}

	t.mu.Lock()
	t.ref.Tokens = append(t.ref.Tokens, issued{
		ID:   body.Token.ID,
		Name: body.Token.Name,
		Role: body.Token.Role,
		Live: true,
		text: body.Text,
	})

	first := 0

	if body.Bootstrap {
		t.ref.Bootstraps++
		t.first[t.ref.Generation]++
		first = t.first[t.ref.Generation]
	}

	reply.State = t.ref
	t.mu.Unlock()

	// One create per open period can be the first token. Two in the same period
	// were both decided from a read that saw an empty table, so both callers
	// were told they closed an open miner: both are admin, and a caller who
	// asked for a guest token was handed admin instead.
	if first > 1 {
		return reply.failed("one-first-token", "%d creates were answered as the first token in one open period", first)
	}

	if body.Bootstrap {
		if body.Token.Role != "admin" {
			return reply.failed("first-token-is-admin", "the first token was issued with role %q", body.Token.Role)
		}

		if len(res.Header.Values("Set-Cookie")) == 0 {
			return reply.failed("first-token-signs-in", "the first token's answer carried no cookie")
		}

		return reply
	}

	if body.Token.Role != want.Role {
		return reply.failed("role-as-asked", "a %q token was created as %q", want.Role, body.Token.Role)
	}

	return reply
}

// change revokes or renames a token. The status is not the point: what the
// change leaves is, so the check finds it.
func (t *tokensTest) change(id uint64, want tokenAction, bearer string) *reply {
	path := fmt.Sprintf("/api/tokens/%d", want.ID)
	method := http.MethodDelete
	var body any

	if want.Op == "rename" {
		method, body = http.MethodPut, map[string]any{"name": want.Name}
	}

	res := t.app.do(call{Method: method, Path: path, Body: body, Bearer: bearer})
	reply := newReply(id).withResult(answer{Status: res.Status, Body: publicBody(res.Body)})

	t.mu.Lock()

	for index := range t.ref.Tokens {
		if t.ref.Tokens[index].ID != want.ID {
			continue
		}

		if want.Op == "revoke" && res.Status == http.StatusOK {
			t.ref.Tokens[index].Live = false
		}

		if want.Op == "rename" && res.Status == http.StatusOK {
			t.ref.Tokens[index].Name = want.Name
		}
	}

	// A revoked last token opens the miner, so the next create is the first one
	// of a new open period and may become admin again.
	live := 0
	for _, token := range t.ref.Tokens {
		if token.Live {
			live++
		}
	}

	if live == 0 && want.Op == "revoke" && res.Status == http.StatusOK {
		t.ref.Generation++
	}

	reply.State = t.ref
	t.mu.Unlock()

	return reply
}

// check holds the app to what the token list must leave behind.
func (t *tokensTest) check(id uint64) *reply {
	t.mu.Lock()
	want := t.ref
	t.mu.Unlock()

	reply := newReply(id).withState(want)

	for _, token := range t.probeTokens() {
		res := t.app.do(call{Method: http.MethodGet, Path: "/api/settings", Bearer: token.text})

		if res.Status == http.StatusTooManyRequests {
			return reply.failed("api-budget", "the trial spent the API allowance: reading as token %d answered 429", token.ID)
		}

		if token.Live {
			if res.Status != http.StatusOK {
				return reply.failed("live-token-reads",
					"token %d (%s, %s) read /api/settings and the app answered %d", token.ID, token.Name, token.Role, res.Status)
			}

			continue
		}

		// With a token still stored, a revoked text is refused at once. With
		// none stored the miner is open, and every caller reads: that state is
		// the one the end of this check names.
		if len(t.live()) > 0 && res.Status != http.StatusUnauthorized {
			return reply.failed("revoked-token-reads-nothing",
				"revoked token %d (%s) read /api/settings while access is on and the app answered %d", token.ID, token.Name, res.Status)
		}
	}

	anon := t.app.do(call{Method: http.MethodGet, Path: "/api/tokens"})

	if anon.Status == http.StatusTooManyRequests {
		return reply.failed("api-budget", "the trial spent the API allowance: reading the token list answered 429")
	}

	if len(t.live()) > 0 {
		if anon.Status != http.StatusUnauthorized {
			return reply.failed("closed-to-anon", "a caller with no token read /api/tokens while access is on and the app answered %d", anon.Status)
		}

		return reply
	}

	// The last token is gone, so the miner is open again without a restart.
	if anon.Status != http.StatusOK {
		return reply.failed("open-again", "with no token left, a caller with none read /api/tokens and the app answered %d", anon.Status)
	}

	return reply
}

func (t *tokensTest) state() any {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.ref
}

func (t *tokensTest) close() {
	t.app.stop()
}
