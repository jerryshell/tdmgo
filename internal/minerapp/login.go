package minerapp

import (
	"context"
	"time"

	"app/miner"
)

// Logout revokes the account's token at Twitch and deletes its jar row, so
// the account's miner waits for a fresh sign-in.
func (s *Service) Logout(ctx context.Context, accountID int64) error {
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

// logTo writes a service line into the account's log buffer, or drops it when
// the account has no runtime yet.
func (s *Service) logTo(accountID int64, level miner.LogLevel, format string, args ...any) {
	if rt := s.runtimeByID(accountID); rt != nil {
		rt.log.Add(level, format, args...)
	}
}
