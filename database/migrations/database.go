package migrations

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ChmodDatabaseFile tightens the SQLite file a database URL names to
// owner-only permissions: the database stores the Twitch token in
// account_tokens, so the file is a credential. A :memory: database has no file,
// and a non-SQLite URL is left to its own server's permissions. The WAL and
// SHM siblings hold recent writes too, so they tighten as well. Exported so
// the service can repeat the pass on start, when a restored backup may have
// come back wider.
func ChmodDatabaseFile(databaseURL, basePath string) error {
	if !strings.HasPrefix(databaseURL, "sqlite:") {
		return nil
	}

	rest := strings.TrimPrefix(databaseURL[len("sqlite:"):], "//")
	path, _, _ := strings.Cut(rest, "?")
	if path == ":memory:" {
		return nil
	}

	if !filepath.IsAbs(path) && basePath != "" {
		path = filepath.Join(basePath, path)
	}

	return chmodOwnerOnly(path, path+"-wal", path+"-shm")
}

// chmodOwnerOnly sets the mode of every existing file to owner-only. Missing
// files are skipped, so the pass is idempotent.
func chmodOwnerOnly(paths ...string) error {
	for _, path := range paths {
		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}

		if info.IsDir() {
			continue
		}

		if err := os.Chmod(path, 0o600); err != nil {
			return err
		}
	}

	return nil
}
