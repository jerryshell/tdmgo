package minerapp

import (
	"context"
	"time"

	"app/miner"
)

// Logout revokes the account's token at Twitch and deletes it, so the
// account's miner waits for a fresh sign-in.
func (s *Service) Logout(ctx context.Context, accountID int64) error {
	s.tokenMu.Lock()
	defer s.tokenMu.Unlock()

	if err := s.revokeToken(ctx, accountID); err != nil {
		s.logTo(accountID, miner.LevelWarn, "could not revoke the token: %s", err.Error())
	}

	if err := s.deleteToken(ctx, accountID); err != nil {
		return err
	}

	s.Engine(ctx, accountID).SetLoggedOut("signed out")
	s.logTo(accountID, miner.LevelInfo, "signed out, the token was revoked")

	return nil
}

// revokeToken invalidates the account's stored token at Twitch, so a copy of it
// that survives in a backup or a packet capture stops working. It returns nil
// when the account holds no token: nothing to revoke is not a failure.
//
// The caller decides what a failed revoke means. Both of them delete the row
// anyway, because a token Twitch will not act on must not keep the miner signed
// in, but they say so in the log.
func (s *Service) revokeToken(ctx context.Context, accountID int64) error {
	token, ok, err := s.StoredToken(ctx, accountID)
	if err != nil {
		return err
	}

	if !ok {
		return nil
	}

	deviceID, _ := s.DeviceID(ctx, accountID)

	revokeCtx, cancel := context.WithTimeout(ctx, revokeTimeout)
	defer cancel()

	return s.newLoginClient(token, deviceID, s.loadSettings(ctx, accountID)).RevokeToken(revokeCtx)
}

// revokeTimeout bounds the revoke request, so a Twitch that never answers
// cannot hold up a sign-out or a delete.
const revokeTimeout = 30 * time.Second

// newLoginClient builds a client for the OAuth calls and, once a token is
// granted, for the miner itself. Tests replace the factory. A sign-in and a
// reload both build their client here from the settings as they are stored, so
// a saved proxy applies on the next sign-in or reload, which is the Reload
// button.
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

// logTo writes a service line into the account's log buffer, or drops it when
// the account has no runtime yet.
func (s *Service) logTo(accountID int64, level miner.LogLevel, format string, args ...any) {
	if rt := s.runtimeByID(accountID); rt != nil {
		rt.log.Add(level, format, args...)
	}
}
