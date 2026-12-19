package main

// The application under test, booted in this process and served through the
// handler the binary serves, so a model drives the real routes, the real
// middleware and the real database layer. Only the database file and the
// directory around it are the trial's own, so a run never touches an install.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	laravel "go.laravel.com"
	"go.laravel.com/crypt"

	"app/bootstrap"
	"app/internal/minerapp"
	"app/services"
)

// answer is what one action returns: the status and the body, so a failure
// report shows what the app said.
type answer struct {
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body"`
}

// call is one request: a method, a path, a body, and the token the caller
// sends. A model states the credential on every call rather than leaving one
// signed in, so a step that acts as two different callers says so.
type call struct {
	Method string
	Path   string
	Body   any
	// Bearer is the token text the caller sends. Empty sends no credential,
	// which is what a visitor to an open miner sends.
	Bearer string
}

// response is what the app answered, headers included: the first token's
// answer carries the cookie that signs its creator in.
type response struct {
	Status int
	Body   []byte
	Header http.Header
}

// apiApp is one trial's application.
type apiApp struct {
	// home is where the host started, so a trial that moved the working
	// directory puts it back before it deletes the directory it moved to.
	home string

	mu  sync.Mutex
	dir string
	app *laravel.App
	// address is this trial's caller. The guard counts a caller's refusals in a
	// map that outlives an application, so a trial reusing the last one's
	// address inherits its block: 429 where the model asked about a rule.
	address string
}

// trialCount names each trial, so no two share an address. The range is the
// one reserved for documentation.
var trialCount atomic.Int64

func nextAddress() string {
	return fmt.Sprintf("198.51.100.%d", trialCount.Add(1)%250+1)
}

func newAPIApp() *apiApp {
	home, err := os.Getwd()
	if err != nil {
		home = os.TempDir()
	}

	return &apiApp{home: home}
}

// boot starts the application on a database in a directory of its own.
func (a *apiApp) boot() error {
	dir, err := os.MkdirTemp("", "tdmgo-tear-")
	if err != nil {
		return err
	}

	a.mu.Lock()
	a.dir = dir
	a.address = nextAddress()
	a.mu.Unlock()

	return a.start(dir)
}

func (a *apiApp) start(dir string) error {
	// The application reads its .env and its storage/ from the project root,
	// and the database path resolves against the working directory. Both are
	// the trial's own directory, so nothing here names the machine it runs on.
	if err := os.Chdir(dir); err != nil {
		return err
	}

	env := map[string]string{
		"APP_ENV":              "testing",
		"APP_DEBUG":            "false",
		"APP_URL":              "http://localhost",
		"BCRYPT_ROUNDS":        "4",
		"BROADCAST_CONNECTION": "discard",
		"CACHE_STORE":          "memory",
		"DATABASE_URL":         "sqlite://" + filepath.Join(dir, "database.sqlite"),
		"FEATURE_STORE":        "memory",
		"MAIL_MAILER":          "log",
		"OTEL_SDK_DISABLED":    "true",
		"QUEUE_CONNECTION":     "sync",
		"SEARCH_ENGINE":        "database",
		"TDMGO_LOG_LEVEL":      "error",
		"SESSION_DRIVER":       "memory",
		"SMS_SENDER":           "log",
		"WORKFLOW_STORE":       "memory",
	}

	for name, value := range env {
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}

	// An install keeps its key in storage/app.key, and a key the test wrote
	// there would be a second home for a fact the install already holds.
	if os.Getenv("APP_KEY") == "" {
		if err := os.Setenv("APP_KEY", crypt.GenerateKey(crypt.AES256CBC)); err != nil {
			return err
		}
	}

	options := bootstrap.Options()
	// The app's own log is not what these tests read, and a trial that failed
	// would otherwise report a page of lines beside its one assertion.
	options.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))

	app, err := laravel.New(options)
	if err != nil {
		return fmt.Errorf("booting the application: %w", err)
	}

	a.mu.Lock()
	a.app = app
	a.mu.Unlock()

	return nil
}

// request sends one call with no credential.
func (a *apiApp) request(method, path string, body any) (int, []byte) {
	answer := a.do(call{Method: method, Path: path, Body: body})

	return answer.Status, answer.Body
}

// do sends one call to the app's handler and returns its whole answer.
func (a *apiApp) do(c call) response {
	a.mu.Lock()
	app := a.app
	a.mu.Unlock()

	if app == nil {
		return response{Status: 0, Body: []byte("the application is not open")}
	}

	var payload io.Reader

	if c.Body != nil {
		encoded, err := json.Marshal(c.Body)
		if err != nil {
			return response{Status: 0, Body: []byte(err.Error())}
		}

		payload = bytes.NewReader(encoded)
	}

	request := httptest.NewRequest(c.Method, c.Path, payload)
	request.Host = "localhost"

	if a.address != "" {
		request.RemoteAddr = a.address + ":51423"
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Requested-With", "XMLHttpRequest")

	if c.Body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	if c.Bearer != "" {
		request.Header.Set("Authorization", "Bearer "+c.Bearer)
	}

	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, request)

	return response{Status: recorder.Code, Body: recorder.Body.Bytes(), Header: recorder.Header()}
}

// publicBody is an answer as a report may carry it: the timestamps go, because
// they come from the wall clock and a replay could not match them, and a token's
// text goes, because a credential never reaches a recording or a failure report.
func publicBody(body []byte) json.RawMessage {
	var fields any
	if err := json.Unmarshal(body, &fields); err != nil {
		return json.RawMessage(body)
	}

	sanitized, err := json.Marshal(withoutPrivate(fields))
	if err != nil {
		return json.RawMessage(body)
	}

	return sanitized
}

// withoutPrivate walks an answer and drops the values a report may not keep.
func withoutPrivate(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		for _, name := range []string{"created_at", "updated_at", "last_used_at", "text"} {
			delete(typed, name)
		}

		for name, inner := range typed {
			typed[name] = withoutPrivate(inner)
		}

		return typed
	case []any:
		for index, inner := range typed {
			typed[index] = withoutPrivate(inner)
		}

		return typed
	default:
		return value
	}
}

// decode reads a JSON answer into want.
func decode(body []byte, want any) error {
	return json.Unmarshal(body, want)
}

// miner returns the application's miner service.
func (a *apiApp) miner() *minerapp.Service {
	a.mu.Lock()
	app := a.app
	a.mu.Unlock()

	if app == nil {
		return nil
	}

	return services.From(app.Context(context.Background())).Miner
}

// stopMiner ends every mining loop the trial started, so a loop owned by one
// trial cannot outlive the application it reads.
func (a *apiApp) stopMiner() {
	if service := a.miner(); service != nil {
		service.Stop()
	}
}

// quietEngines ends every mining loop and websocket the trial opened, so a
// trial that signed in cannot leave a live connection behind.
func (a *apiApp) quietEngines() {
	a.stopMiner()

	service := a.miner()
	if service == nil {
		return
	}

	a.mu.Lock()
	app := a.app
	a.mu.Unlock()
	if app == nil {
		return
	}

	ctx := app.Context(context.Background())
	if accounts, err := service.Accounts(ctx); err == nil {
		for _, account := range accounts {
			service.Engine(ctx, account.ID).SetLoggedOut("trial closed")
		}
	}
}

// stop closes the application and deletes everything the trial wrote.
func (a *apiApp) stop() {
	a.mu.Lock()
	app, dir := a.app, a.dir
	a.app, a.dir = nil, ""
	a.mu.Unlock()

	if app != nil {
		_ = app.Close()
	}

	if dir != "" {
		_ = os.Chdir(a.home)
		_ = os.RemoveAll(dir)
	}
}
