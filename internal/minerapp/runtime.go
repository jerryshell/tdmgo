package minerapp

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"app/miner"
)

// runtime is one account's engine and its live state. The engine, its log
// buffer, and the mining loop belong to the account alone.
type runtime struct {
	mu sync.Mutex

	accountID int64
	engine    *miner.Engine
	log       *miner.LogBuffer
	cancel    context.CancelFunc
	claimCtx  context.Context
	running   bool
}

// start runs the mining loop until Stop or the context ends. It is safe to
// call more than once.
func (r *runtime) start(ctx context.Context, engine *miner.Engine) {
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()

		return
	}

	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	r.cancel = cancel
	r.claimCtx = runCtx
	r.running = true
	r.mu.Unlock()

	go func() {
		defer func() {
			r.mu.Lock()
			r.running = false
			r.mu.Unlock()
		}()

		engine.Run(runCtx)
	}()
}

// stop ends the mining loop.
func (r *runtime) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.cancel != nil {
		r.cancel()
		r.cancel = nil
	}

	r.running = false
}

// runningNow reports whether the mining loop runs.
func (r *runtime) runningNow() bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.running
}

// storeScope returns the context claim writes use. It is nil before Start.
func (r *runtime) storeScope() context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.claimCtx
}

// runtimeShell returns the account's runtime, creating the shell (log buffer
// included, engine not) when it does not exist yet.
func (s *Service) runtimeShell(accountID int64) *runtime {
	s.mu.Lock()
	defer s.mu.Unlock()

	rt, ok := s.runtimes[accountID]
	if !ok {
		rt = &runtime{accountID: accountID, log: miner.NewLogBuffer(1000)}
		s.runtimes[accountID] = rt
	}

	return rt
}

// runtimeFor returns the account's runtime, creating the engine structure on
// first use. It never starts the loop.
func (s *Service) runtimeFor(ctx context.Context, accountID int64) *runtime {
	rt := s.runtimeShell(accountID)

	rt.mu.Lock()
	defer rt.mu.Unlock()

	if rt.engine == nil {
		rt.engine, _ = s.buildEngine(ctx, rt)
	}

	return rt
}

// runtimeByID returns the account's runtime without creating one, so read-only
// paths never build an engine.
func (s *Service) runtimeByID(accountID int64) *runtime {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.runtimes[accountID]
}

// buildEngine loads the account's settings and stored cookie jar, then builds
// the engine. Callers hold the runtime's mutex. A jar or login problem leaves
// a usable logged-out engine and returns the error that explains it.
func (s *Service) buildEngine(ctx context.Context, rt *runtime) (*miner.Engine, error) {
	settings := s.loadSettings(ctx, rt.accountID)

	engine := miner.NewEngine(miner.EngineOptions{
		Settings: settings,
		Log:      rt.log,
		OnClaim:  func(event miner.ClaimEvent) { s.storeClaim(rt.accountID, event) },
	})

	return engine, s.attachClient(ctx, engine, rt.accountID, settings)
}

// attachClient validates the stored jar and installs the client.
func (s *Service) attachClient(ctx context.Context, engine *miner.Engine, accountID int64, settings miner.Settings) error {
	token, ok, err := s.StoredToken(ctx, accountID)
	if err != nil {
		engine.SetLoggedOut(fmt.Sprintf("cookie jar: %s", err.Error()))

		return err
	}

	if !ok {
		err := errors.New("no cookie jar stored")
		engine.SetLoggedOut("cookie jar: no cookie jar stored; paste one in Settings or sign in")

		return err
	}

	deviceID, _ := s.DeviceID(ctx)
	client := s.newLoginClient(token, deviceID, settings)

	if _, err := client.Validate(ctx); err != nil {
		engine.SetLoggedOut(fmt.Sprintf("login failed: %s", err.Error()))

		return err
	}

	engine.SetClient(client)

	return nil
}
