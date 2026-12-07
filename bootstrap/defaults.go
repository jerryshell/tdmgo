package bootstrap

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

// DefaultAppURL is the address a fresh install answers on, and the value that
// says the operator has not named one. Trusting any host is safe only while it
// stays: a named address narrows the trusted hosts to itself.
func DefaultAppURL(port int) string {
	return fmt.Sprintf("http://localhost:%d", port)
}

// configure fills in the settings an unpacked release would otherwise force
// someone to write by hand. A downloaded binary then serves with no .env: it
// keeps its database and its key in storage/ beside itself.
func configure(cfg *config.Config, env *config.Env) {
	root := cfg.App.BasePath

	if strings.TrimSpace(cfg.Database.URL) == "" {
		cfg.Database.URL = "sqlite:" + filepath.ToSlash(filepath.Join("storage", "database.sqlite"))
	}

	// The framework fills these with its own defaults, so the check reads the
	// environment rather than the value it already resolved.
	if strings.TrimSpace(env.String("APP_NAME", "")) == "" {
		cfg.App.Name = "TDM Go"
	}

	if strings.TrimSpace(env.String("APP_URL", "")) == "" {
		cfg.App.URL = DefaultAppURL(cfg.Server.Port)
	}

	// A miner on a home server is opened from a phone, so it listens on every
	// interface until the operator says otherwise.
	if strings.TrimSpace(env.String("SERVER_HOST", "")) == "" {
		cfg.Server.Host = "0.0.0.0"
	}

	if strings.HasPrefix(cfg.Database.URL, "sqlite:") {
		if err := os.MkdirAll(filepath.Join(root, "storage"), 0o700); err != nil {
			slog.Warn("cannot create the storage directory", "error", err)
		}
	}

	if strings.TrimSpace(cfg.App.Key) == "" {
		cfg.App.Key = keyFromDisk(root, cfg.App.Cipher)
	}
}

// keyFromDisk reads the key a previous run wrote, or writes a new one. The key
// encrypts the session cookie and the stored token text, so it has to outlive
// a restart: a new key on every boot would sign everyone out and make the
// tokens unreadable.
func keyFromDisk(root string, cipher crypt.Cipher) string {
	path := filepath.Join(root, "storage", "app.key")

	key, err := os.ReadFile(path)
	if err == nil && strings.TrimSpace(string(key)) != "" {
		return strings.TrimSpace(string(key))
	}

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("cannot read the application key, generating one", "path", path, "error", err)
	}

	generated := crypt.GenerateKey(cipher)
	if err := os.WriteFile(path, []byte(generated+"\n"), 0o600); err != nil {
		slog.Error("cannot store the application key; this run signs nobody in", "path", path, "error", err)

		return generated
	}

	slog.Info("created an application key", "path", path)

	return generated
}

// serving reports whether the process is about to serve, rather than run a
// named command. Global flags may come before the command, so the first token
// that is not a flag decides.
func serving(args []string) bool {
	// A test binary carries flags of its own: it is not this application's
	// command line, and the suite migrates for itself.
	if flag.Lookup("test.v") != nil {
		return false
	}

	for _, arg := range args {
		if strings.HasPrefix(arg, "-") {
			continue
		}

		return arg == "serve"
	}

	return true
}

// migrateBeforeServing brings the database up to date when the process is
// about to serve. An install that unzips a release and runs the binary has no
// deploy step, so the binary does it: a new migration applies on restart.
func migrateBeforeServing(app *laravel.App) {
	if !serving(os.Args[1:]) {
		return
	}

	ctx := app.Context(context.Background())
	if _, err := db.SelectOne[int64](ctx, "select 1"); err != nil {
		slog.Error("database is not reachable", "error", err)

		return
	}

	if err := app.Call(ctx, console.New(nil, io.Discard, io.Discard), "migrate", "--force"); err != nil {
		slog.Error("migrations failed", "error", err)
	}
}
