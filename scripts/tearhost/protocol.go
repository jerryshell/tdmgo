package main

// The frame layer of tear's host protocol, version 4: one JSON object per line
// in on the request channel, one reply object per line out. tear starts this
// program, sends it one request at a time, and keeps it warm across trials.
//
// The shape of every frame is tear's, so it is not described twice here: the
// specification is tear's reference/host-protocol page, and the strict decoder
// this program has to satisfy is `decodeSystemReply` in tear's
// hosts/typescript/src/system/protocol.ts. A field below marked required is
// one that decoder fails a run for leaving out.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
)

const (
	protocolVersion = 4
	// hostName is the one node this host serves. It is the name the test's
	// `hosts` list carries and the name tear addresses its actions to.
	hostName = "engine"
)

// request is the part of a tear request this host reads. Everything else tear
// sends is ignored on purpose: a field this host does not use cannot go stale.
type request struct {
	V       int             `json:"v"`
	ID      uint64          `json:"id"`
	Op      string          `json:"op"`
	Test    string          `json:"test"`
	Bug     *string         `json:"bug"`
	Restart bool            `json:"restart"`
	Action  json.RawMessage `json:"action"`
	Sched   schedules       `json:"schedules"`
}

// schedules tells the host how wide the step is and who goes first. This app
// runs its own tasks, so only the width is read here.
type schedules struct {
	Runtime *schedule `json:"runtime"`
}

type schedule struct {
	Calls *int `json:"calls"`
}

// calls is the number of actions in the step, never less than one.
func (s schedules) calls() int {
	if s.Runtime != nil && s.Runtime.Calls != nil && *s.Runtime.Calls > 1 {
		return *s.Runtime.Calls
	}

	return 1
}

// reply is one frame out. The fields tear requires are always written, so
// their names live here once instead of in every handler.
type reply struct {
	V      int    `json:"v"`
	ID     uint64 `json:"id"`
	OK     bool   `json:"ok"`
	Result any    `json:"result,omitempty"`
	Error  *fail  `json:"error,omitempty"`
	Idle   bool   `json:"idle"`
	Out    []any  `json:"out"`
	// NextTimerNs stays null: the app has no timer tear can see. A trial that
	// waits on one waits for real time.
	NextTimerNs any            `json:"nextTimerNs"`
	Timers      map[string]any `json:"timers"`
	Events      []any          `json:"events"`
	Done        []any          `json:"done"`
	Decisions   decisions      `json:"decisions"`
	Nodes       []any          `json:"nodes"`
	State       any            `json:"state,omitempty"`
	// haveResult marks a reply whose result is null on purpose, which the
	// encoder must still write: tear reads a missing result as a different
	// reply from an empty one.
	haveResult bool
}

type decisions struct {
	Platform log `json:"platform"`
	Runtime  log `json:"runtime"`
}

// log is one scheduler's record. This app leaves the order to its own
// goroutines, so every log is empty and `forced` names how many points had no
// choice at all.
type log struct {
	Decisions []any `json:"decisions"`
	Forced    int   `json:"forced"`
}

type fail struct {
	Kind    string   `json:"kind"`
	Message string   `json:"message"`
	Failure *failure `json:"failure,omitempty"`
}

// failure is an assertion's identity. tear shrinks and groups by its name, so
// every assertion in this host carries one.
type failure struct {
	Name     string `json:"name"`
	Message  string `json:"message"`
	KnownBug bool   `json:"knownBug,omitempty"`
}

// knownBugs names the assertions this host found a real bug behind and left in
// the program it tests. tear ends such a trial cleanly and counts it, so a run
// keeps exploring the rest of the model instead of stopping on a bug that is
// already filed. A bug that is fixed no longer fires, and a regression behind a
// fix shows up again only once its line is deleted: delete the line in the same
// commit as the fix.
//
// The bugs the first three models found are fixed, and the Go tests that hold
// each of them are named in `AGENTS.md` under Guards. A finding that is
// reported but not fixed is filed here, with the assertion's name.
var knownBugs = map[string]bool{
	// A start and a stop at once leave the stored stop flag, the engine flag
	// and the mining loop disagreeing; see the miner-switch model.
	"running-and-stopped-disagree": true,
	// A full settings save writes its rows one at a time, and a read beside it
	// sees rows from two different profiles.
	"settings-consistent": true,
	// Signing in while the account is stopped clears the stopped state on the
	// engine while the stopped flag stays set.
	"stopped-state": true,
	// An account name is logged raw, so a newline in it splits one log line
	// into two.
	"log-one-line": true,
	// A sign-in, a reload and a logout change the stored token and the engine
	// client without one piece of work, so the two can disagree.
	"engine-matches-stored-login":     true,
	"engine-logged-out-with-no-token": true,
}

func newReply(id uint64) *reply {
	return &reply{
		V:           protocolVersion,
		ID:          id,
		OK:          true,
		Idle:        true,
		Out:         []any{},
		NextTimerNs: nil,
		Timers:      map[string]any{hostName: nil},
		Events:      []any{},
		Done:        []any{},
		Decisions:   decisions{Platform: log{Decisions: []any{}}, Runtime: log{Decisions: []any{}}},
		Nodes:       []any{},
	}
}

// withResult returns the reply carrying result, even when result is null.
func (r *reply) withResult(result any) *reply {
	r.Result = result
	r.haveResult = true

	return r
}

func (r *reply) withState(state any) *reply {
	r.State = state

	return r
}

// failed turns the reply into an assertion failure under name.
func (r *reply) failed(name string, format string, args ...any) *reply {
	message := fmt.Sprintf(format, args...)
	r.OK = false
	r.Result = nil
	r.haveResult = false
	r.Error = &fail{Kind: "assert", Message: message, Failure: &failure{Name: name, Message: message}}

	if knownBugs[name] {
		r.Error.Failure.KnownBug = true
	}

	return r
}

// encode writes the frame. A result that is null on purpose is spliced in
// because encoding/json drops a nil interface behind `omitempty`.
func (r *reply) encode() ([]byte, error) {
	if !r.haveResult {
		return json.Marshal(r)
	}

	type plain reply
	fields := map[string]any{}

	raw, err := json.Marshal((*plain)(r))
	if err != nil {
		return nil, err
	}

	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}

	fields["result"] = r.Result

	return json.Marshal(fields)
}

// serve reads requests and writes replies until the input ends. Writes are
// serialized because a concurrent step answers several actions at once.
type serve struct {
	// tests are the models this host serves, in the order describe lists them.
	tests []model
	// current is the model of the open trial.
	current model
	out     *bufio.Writer
	mu      sync.Mutex
	// round holds the actions of a step tear sends several at a time, and
	// roundWidth is how many it is waiting for.
	round      []queued
	roundWidth int
}

// model is one tear test. This app runs its own tasks, so a model owns both
// halves a TypeScript test splits: the app it drives and the oracle it holds
// the app to.
type model interface {
	// infos lists what tear needs to know before it opens the trial.
	infos() []any
	// open starts a fresh app for one trial.
	open(bug *string) error
	// choices offers the actions possible now.
	choices() []any
	// act performs one action on the app. width is how many actions this step
	// runs at once, so a rule that needs the state to stand still can say so.
	act(id uint64, action json.RawMessage, width int) *reply
	// check holds the app to the oracle.
	check(id uint64) *reply
	// state is the oracle as tear reports it.
	state() any
	// close ends the trial and deletes what it wrote.
	close()
}

type queued struct {
	id     uint64
	action json.RawMessage
}

func main() {
	in := os.Stdin
	out := os.Stdout

	// tear passes the two channels as descriptors so nothing the app prints
	// reaches them. Without them the host serves on stdin and stdout, which is
	// how a person drives it by hand.
	if fds := os.Getenv("TEAR_CHANNEL_FDS"); fds != "" {
		parts := strings.Split(fds, ",")
		if len(parts) == 2 {
			first, err1 := strconv.Atoi(parts[0])
			second, err2 := strconv.Atoi(parts[1])

			if err1 == nil && err2 == nil {
				in = os.NewFile(uintptr(first), "tear-in")
				out = os.NewFile(uintptr(second), "tear-out")
			}
		}
	}

	s := &serve{
		tests: []model{newSettingsTest(), newAccountsTest(), newTokensTest(), newMinerRunTest(), newSettingsSnapshotTest(), newSignInStoppedTest(), newLogLinesTest(), newLoginStateTest()},
		out:   bufio.NewWriter(out),
	}

	if err := s.run(bufio.NewReader(in)); err != nil {
		fmt.Fprintf(os.Stderr, "tearhost: %v\n", err)
		os.Exit(1)
	}
}

func (s *serve) run(in *bufio.Reader) error {
	for {
		line, err := in.ReadBytes('\n')
		if len(line) == 0 && err != nil {
			if err == io.EOF {
				s.closeTrial()

				return nil
			}

			return err
		}

		trimmed := strings.TrimSpace(string(line))

		if trimmed != "" {
			if err := s.handle(trimmed); err != nil {
				return err
			}
		}

		if err != nil {
			if err == io.EOF {
				s.closeTrial()

				return nil
			}

			return err
		}
	}
}

func (s *serve) handle(line string) error {
	var req request
	if err := json.Unmarshal([]byte(line), &req); err != nil {
		return fmt.Errorf("a request is not JSON: %w", err)
	}

	switch req.Op {
	case "describe":
		infos := []any{}
		for _, test := range s.tests {
			infos = append(infos, test.infos()...)
		}

		return s.write(newReply(req.ID).withResult(map[string]any{"tests": infos}))
	case "open":
		s.closeTrial()

		chosen := s.find(req.Test)
		if chosen == nil {
			return s.write(newReply(req.ID).failed("open", "no test named %q", req.Test))
		}

		if err := chosen.open(req.Bug); err != nil {
			return s.write(newReply(req.ID).failed("open", "%s", err.Error()))
		}

		s.current = chosen
		s.round = nil
		s.roundWidth = 0

		return s.write(newReply(req.ID).withState(chosen.state()))
	case "choices":
		choices := []any{}
		if s.current != nil {
			choices = s.current.choices()
		}

		return s.write(newReply(req.ID).withResult(map[string]any{"choices": choices}))
	case "act":
		return s.enqueue(req)
	case "check":
		if s.current == nil {
			return s.write(newReply(req.ID).withResult(nil))
		}

		return s.write(s.current.check(req.ID))
	case "settle":
		if s.current == nil {
			return s.write(newReply(req.ID).withResult(nil))
		}

		state := s.current.state()

		return s.write(newReply(req.ID).withResult(state).withState(state))
	case "close":
		s.closeTrial()

		return s.write(newReply(req.ID))
	case "reply", "turn", "evict":
		// This host sends nothing to other hosts and runs no timer of its own,
		// so tear has no reply or turn to deliver here.
		return s.write(newReply(req.ID))
	default:
		reply := newReply(req.ID)
		reply.OK = false
		reply.Error = &fail{Kind: "protocol", Message: "unknown op " + req.Op}

		return s.write(reply)
	}
}

// enqueue collects a step's actions and runs them together once the step is
// whole, so a race between two calls is a race and not two sequential calls.
func (s *serve) enqueue(req request) error {
	s.round = append(s.round, queued{id: req.ID, action: req.Action})

	if len(s.round) == 1 {
		s.roundWidth = req.Sched.calls()
	}

	if len(s.round) < s.roundWidth {
		return nil
	}

	batch := s.round
	width := s.roundWidth
	s.round = nil
	s.roundWidth = 0
	replies := make([]*reply, len(batch))

	var wg sync.WaitGroup
	for index, item := range batch {
		wg.Add(1)

		go func() {
			defer wg.Done()

			replies[index] = s.current.act(item.id, item.action, width)
		}()
	}

	wg.Wait()

	for _, item := range replies {
		if err := s.write(item); err != nil {
			return err
		}
	}

	return nil
}

func (s *serve) closeTrial() {
	if s.current == nil {
		return
	}

	test := s.current
	s.current = nil
	s.round = nil
	test.close()
}

// find returns the model tear named, or the only one this host serves.
func (s *serve) find(id string) model {
	if id == "" && len(s.tests) == 1 {
		return s.tests[0]
	}

	for _, test := range s.tests {
		for _, info := range test.infos() {
			if named, ok := info.(map[string]any)["id"].(string); ok && named == id {
				return test
			}
		}
	}

	return nil
}

func (s *serve) write(r *reply) error {
	line, err := r.encode()
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, err := s.out.Write(append(line, '\n')); err != nil {
		return err
	}

	return s.out.Flush()
}
