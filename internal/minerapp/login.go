package minerapp

import (
	"context"
	"errors"
	"time"

	"app/miner"
)

// Device login states the web interface polls.
const (
	LoginIdle    = "idle"
	LoginPending = "pending"
	LoginDone    = "done"
	LoginError   = "error"
)

// DeviceLoginState describes one device-code login for the interface.
type DeviceLoginState struct {
	Status          string `json:"status"`
	UserCode        string `json:"user_code,omitempty"`
	VerificationURI string `json:"verification_uri,omitempty"`
	Login           string `json:"login,omitempty"`
	Error           string `json:"error,omitempty"`
}

// loginFlow is the device login the service runs at most one of. It signs in
// the account it started for.
type loginFlow struct {
	accountID int64
	state     DeviceLoginState
	cancel    context.CancelFunc
}

// StartDeviceLogin asks Twitch for a login code and polls until the person
// enters it, then replaces the account's cookie jar and signs it in.
func (s *Service) StartDeviceLogin(ctx context.Context, accountID int64) (DeviceLoginState, error) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()

	if s.login != nil && s.login.cancel != nil {
		if s.login.accountID != accountID {
			return DeviceLoginState{Status: LoginError, Error: "another account is signing in"}, errors.New("another account is signing in")
		}

		// One flow at a time; the interface keeps polling this one.
		return s.login.state, nil
	}

	deviceID, _ := s.DeviceID(ctx)
	bootstrap := s.newLoginClient("", deviceID, s.loadSettings(ctx, accountID))

	codeCtx, codeCancel := context.WithTimeout(ctx, 30*time.Second)
	code, err := bootstrap.RequestDeviceCode(codeCtx)
	codeCancel()

	if err != nil {
		return DeviceLoginState{Status: LoginError, Error: err.Error()}, err
	}

	pollCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	s.login = &loginFlow{
		accountID: accountID,
		state: DeviceLoginState{
			Status:          LoginPending,
			UserCode:        code.UserCode,
			VerificationURI: code.VerificationURI,
		},
		cancel: cancel,
	}
	state := s.login.state

	s.logTo(accountID, miner.LevelInfo, "device login started; enter the code at %s", code.VerificationURI)

	go s.pollDeviceLogin(pollCtx, accountID, deviceID, code)

	return state, nil
}

// pollDeviceLogin waits for the person to enter the code, then signs the
// account in with the granted token. It runs on its own goroutine.
func (s *Service) pollDeviceLogin(ctx context.Context, accountID int64, deviceID string, code miner.DeviceCode) {
	interval := code.Interval
	deadline := time.Now().Add(time.Duration(code.ExpiresIn) * time.Second)

	for {
		select {
		case <-ctx.Done():
			s.setLoginState(DeviceLoginState{Status: LoginIdle})

			return
		case <-time.After(time.Duration(interval) * time.Second):
		}

		if time.Now().After(deadline) {
			s.setLoginState(DeviceLoginState{
				Status: LoginError,
				Error:  miner.ErrDeviceCodeExpired.Error(),
			})

			return
		}

		settings := s.loadSettings(ctx, accountID)
		pollCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		poll, err := s.newLoginClient("", deviceID, settings).PollDeviceCode(pollCtx, code.DeviceCode, interval)
		cancel()

		switch {
		case err == nil && poll.SlowDown:
			interval += 5
		case err == nil && poll.Pending:
		case err == nil:
			s.finishDeviceLogin(ctx, accountID, deviceID, poll.Token)

			return
		case errors.Is(err, miner.ErrDeviceCodeExpired), errors.Is(err, miner.ErrDeviceCodeDenied):
			s.logTo(accountID, miner.LevelWarn, "device login failed: %s", err.Error())
			s.setLoginState(DeviceLoginState{Status: LoginError, Error: err.Error()})

			return
		default:
			// A network stumble is not the end of the flow, so keep polling
			// until the code expires.
			s.logTo(accountID, miner.LevelWarn, "device login poll failed: %s", err.Error())
		}
	}
}

// finishDeviceLogin stores the granted token as the account's cookie jar row
// and signs its miner in with a validated client.
func (s *Service) finishDeviceLogin(ctx context.Context, accountID int64, deviceID, token string) {
	signed := s.newLoginClient(token, deviceID, s.loadSettings(ctx, accountID))

	validateCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	identity, err := signed.Validate(validateCtx)
	cancel()

	if err != nil {
		s.logTo(accountID, miner.LevelError, "device login failed: the code was granted but the token is refused: %s", err.Error())
		s.setLoginState(DeviceLoginState{Status: LoginError, Error: err.Error()})

		return
	}

	if err := s.storeJar(ctx, accountID, miner.AuthTokenJar(token)); err != nil {
		s.logTo(accountID, miner.LevelError, "device login failed: the jar could not be stored: %s", err.Error())
		s.setLoginState(DeviceLoginState{Status: LoginError, Error: err.Error()})

		return
	}

	s.Engine(ctx, accountID).SetClient(signed)

	s.logTo(accountID, miner.LevelInfo, "device login successful, user ID: %s", identity.UserID)
	s.setLoginState(DeviceLoginState{Status: LoginDone, Login: identity.Login})
}

// logTo writes a service line into the account's log buffer, or drops it when
// the account has no runtime yet.
func (s *Service) logTo(accountID int64, level miner.LogLevel, format string, args ...any) {
	if rt := s.runtimeByID(accountID); rt != nil {
		rt.log.Add(level, format, args...)
	}
}

// DeviceLogin reports the device login flow's progress for the account.
func (s *Service) DeviceLogin(ctx context.Context, accountID int64) DeviceLoginState {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()

	if s.login == nil || s.login.accountID != accountID {
		return DeviceLoginState{Status: LoginIdle}
	}

	return s.login.state
}

// CancelDeviceLogin stops waiting for the person to enter the code.
func (s *Service) CancelDeviceLogin(ctx context.Context, accountID int64) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()

	if s.login == nil || s.login.accountID != accountID {
		return
	}

	if s.login.cancel != nil {
		s.login.cancel()
	}

	s.login.state = DeviceLoginState{Status: LoginIdle}
	s.logTo(accountID, miner.LevelInfo, "device login cancelled")
}

// cancelLoginFor ends a device login that targets the account, so deleting it
// cannot finish a flow for a removed account.
func (s *Service) cancelLoginFor(accountID int64) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()

	if s.login == nil || s.login.accountID != accountID {
		return
	}

	if s.login.cancel != nil {
		s.login.cancel()
	}

	s.login.state = DeviceLoginState{Status: LoginIdle}
}

// Logout revokes the account's token at Twitch and deletes its jar row, so
// the account's miner waits for a fresh sign-in.
func (s *Service) Logout(ctx context.Context, accountID int64) error {
	s.CancelDeviceLogin(ctx, accountID)

	if token, ok, err := s.storedToken(ctx, accountID); err == nil && ok && token != "" {
		deviceID, _ := s.DeviceID(ctx)

		revokeCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := s.newLoginClient(token, deviceID, s.loadSettings(ctx, accountID)).RevokeToken(revokeCtx)
		cancel()

		if err != nil {
			// The jar row is deleted anyway: a token that cannot be revoked
			// should not keep the miner signed in.
			s.logTo(accountID, miner.LevelWarn, "could not revoke the token: %s", err.Error())
		}
	}

	if err := s.deleteJar(ctx, accountID); err != nil {
		return err
	}

	s.Engine(ctx, accountID).SetLoggedOut("signed out; the cookie jar was removed")
	s.logTo(accountID, miner.LevelInfo, "signed out, the token was revoked")

	return nil
}

// setLoginState records the flow's progress; the poller calls it.
func (s *Service) setLoginState(state DeviceLoginState) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()

	if s.login == nil {
		s.login = &loginFlow{state: state}

		return
	}

	s.login.state = state

	if state.Status != LoginPending {
		s.login.cancel = nil
	}

	// A failed settle is worth a line: timeouts, denials and Twitch errors
	// otherwise vanish between two polls. Success and cancellation log where
	// they happen.
	if state.Status == LoginError {
		s.logTo(s.login.accountID, miner.LevelError, "device login failed: %s", state.Error)
	}
}

// newLoginClient builds a client for the OAuth calls and, once a token is
// granted, for the miner itself. Tests replace the factory.
func (s *Service) newLoginClient(token, deviceID string, settings miner.Settings) *miner.Client {
	if s.loginClient != nil {
		return s.loginClient(token, deviceID)
	}

	return miner.NewClient(token, miner.ClientOptions{
		ConnectionQuality: settings.ConnectionQuality,
		DeviceID:          deviceID,
		Proxy:             settings.Proxy,
	})
}
