package migrations

import (
	"os"
	"path/filepath"
	"testing"
)

func TestChmodDatabaseFileTightensTheDatabaseAndItsSiblings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "database.sqlite")

	for _, name := range []string{path, path + "-wal", path + "-shm"} {
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	if err := ChmodDatabaseFile("sqlite:"+path, ""); err != nil {
		t.Fatalf("ChmodDatabaseFile() error = %v", err)
	}

	for _, name := range []string{path, path + "-wal", path + "-shm"} {
		info, err := os.Stat(name)
		if err != nil {
			t.Fatalf("stat %s: %v", name, err)
		}

		if info.Mode().Perm() != 0o600 {
			t.Fatalf("%s mode = %o, want 600", name, info.Mode().Perm())
		}
	}
}

func TestChmodDatabaseFileSkipsMissingAndNonFileDatabases(t *testing.T) {
	t.Parallel()

	if err := ChmodDatabaseFile("sqlite:"+filepath.Join(t.TempDir(), "missing.sqlite"), ""); err != nil {
		t.Fatalf("ChmodDatabaseFile() error = %v, want a missing file to be skipped", err)
	}

	if err := ChmodDatabaseFile("sqlite::memory:", ""); err != nil {
		t.Fatalf("ChmodDatabaseFile() error = %v, want :memory: to be skipped", err)
	}

	if err := ChmodDatabaseFile("postgres://127.0.0.1/app", ""); err != nil {
		t.Fatalf("ChmodDatabaseFile() error = %v, want a non-sqlite URL to be skipped", err)
	}
}
