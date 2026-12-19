package minerapp

import (
	"context"
	"fmt"
	"os"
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
	// generation names the loop that owns running, so a goroutine from an
	// earlier start cannot clear the flag of a newer one.
	generation uint64
	// done closes when the loop goroutine returns, so a stop ends the loop
	// before a later start launches another one beside it.
	done chan struct{}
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
	r.generation++
	generation := r.generation
	done := make(chan struct{})
	r.cancel = cancel
	r.claimCtx = runCtx
	r.running = true
	r.done = done
	r.mu.Unlock()

	go func() {
		defer func() {
			close(done)

			r.mu.Lock()
			if r.generation == generation {
				r.running = false
			}
			r.mu.Unlock()
		}()

		engine.Run(runCtx)
	}()
}

// stop ends the mining loop and waits for it to return, so two loops never
// run for one account and the running flag belongs to the loop that exists.
func (r *runtime) stop() {
	r.mu.Lock()
	cancel := r.cancel
	done := r.done
	r.cancel = nil
	r.done = nil
	r.running = false
	r.generation++
	r.mu.Unlock()

	if cancel != nil {
		cancel()
	}

	if done != nil {
		<-done
	}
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
// included, engine not) when it does not exist yet. The buffer writes to the
// process log from its first line, so a session that never opens the interface
// still leaves one.
func (s *Service) runtimeShell(accountID int64) *runtime {
	s.mu.Lock()
	defer s.mu.Unlock()

	rt, ok := s.runtimes[accountID]
	if !ok {
		rt = &runtime{accountID: accountID, log: newAccountLog(accountID, s.logLevel, os.Stderr)}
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

// buildEngine loads the account's settings and stored token, then builds the
// engine. Callers hold the runtime's mutex. A token or login problem leaves a
// usable logged-out engine and returns the error that explains it.
func (s *Service) buildEngine(ctx context.Context, rt *runtime) (*miner.Engine, error) {
	settings := s.loadSettings(ctx, rt.accountID)

	engine := miner.NewEngine(miner.EngineOptions{
		Settings: settings,
		Log:      rt.log,
		OnClaim:  func(event miner.ClaimEvent) { s.storeClaim(rt.accountID, event) },
		// The accounts of this install start together, so each one waits its own
		// share of the interval before it asks Twitch for an inventory.
		Stagger: miner.RefreshStagger(rt.accountID, miner.RefreshInterval(settings)),
	})

	return engine, s.attachClient(ctx, engine, rt.accountID, settings)
}

// attachClient validates the stored token and installs the client.
func (s *Service) attachClient(ctx context.Context, engine *miner.Engine, accountID int64, settings miner.Settings) error {
	token, ok, err := s.StoredToken(ctx, accountID)
	if err != nil {
		engine.SetLoggedOut(fmt.Sprintf("token: %s", err.Error()))

		return err
	}

	if !ok {
		engine.SetLoggedOut(ErrNoSignIn.Error())

		return ErrNoSignIn
	}

	deviceID, _ := s.DeviceID(ctx, accountID)
	client := s.newLoginClient(token, deviceID, settings)

	if _, err := client.Validate(ctx); err != nil {
		engine.SetLoggedOut(fmt.Sprintf("login failed: %s", err.Error()))

		return err
	}

	engine.SetClient(client)

	return nil
}
