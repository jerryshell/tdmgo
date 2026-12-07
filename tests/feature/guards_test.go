package feature_test

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// backticked reads one fact out of a guard bullet: a test name or a file.
var backticked = regexp.MustCompile("`([^`]+)`")

// topLevelTest finds a test function declared at column zero, so a helper that
// mentions one in a comment does not count.
var topLevelTest = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]+)\(`)

// skipDirs are folders a test file never lives in.
var skipDirs = map[string]bool{"node_modules": true, ".git": true, "storage": true, "dist": true}

// guard is one bullet of the Guards section and the tests it names.
type guard struct {
	line  string
	tests []string
}

// TestEveryGuardNamesATestThatExists guards the map from a rule to the test
// that fails when it breaks. That map is the only copy of the rule-to-test
// link, and a renamed or deleted test leaves it pointing at nothing, so a rule
// that no test defends reads as defended. A stale name fails here, and the fix
// is in AGENTS.md, in the same commit as the rename.
func TestEveryGuardNamesATestThatExists(t *testing.T) {
	root := filepath.Join("..", "..")

	declared := declaredTests(t, root)
	guards := readGuards(t, root)

	if len(guards) == 0 {
		t.Fatal("AGENTS.md has no Guards section, or no bullet names a test")
	}

	for _, entry := range guards {
		for _, name := range entry.tests {
			if len(declared[name]) == 0 {
				t.Errorf("AGENTS.md points at %s, which no test file declares: %s", name, entry.line)
			}
		}
	}
}

// readGuards parses every bullet of the Guards section.
func readGuards(t *testing.T, root string) []guard {
	t.Helper()

	file, err := os.Open(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatalf("open AGENTS.md: %v", err)
	}
	defer file.Close()

	var guards []guard

	inSection := false

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()

		switch {
		case line == "## Guards":
			inSection = true

			continue
		case inSection && strings.HasPrefix(line, "## "):
			inSection = false
		case !inSection:
			continue
		}

		if !strings.HasPrefix(line, "- ") {
			continue
		}

		entry := guard{line: line}

		for _, fact := range backticked.FindAllStringSubmatch(line, -1) {
			if strings.HasSuffix(fact[1], "_test.go") {
				if _, err := os.Stat(filepath.Join(root, fact[1])); err != nil {
					t.Errorf("guard names %s, which does not exist", fact[1])
				}

				continue
			}

			if strings.HasPrefix(fact[1], "Test") {
				entry.tests = append(entry.tests, fact[1])
			}
		}

		if len(entry.tests) > 0 {
			guards = append(guards, entry)
		}
	}

	if err := scanner.Err(); err != nil {
		t.Fatalf("scan AGENTS.md: %v", err)
	}

	return guards
}

// declaredTests indexes every test function by the file that declares it.
func declaredTests(t *testing.T, root string) map[string]map[string]bool {
	t.Helper()

	declared := map[string]map[string]bool{}

	for _, file := range goTestFiles(t, root) {
		source, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}

		for _, match := range topLevelTest.FindAllStringSubmatch(string(source), -1) {
			if declared[match[1]] == nil {
				declared[match[1]] = map[string]bool{}
			}

			declared[match[1]][file] = true
		}
	}

	return declared
}

// goTestFiles lists every _test.go file in the repository, spelled the way a
// guard bullet spells it.
func goTestFiles(t *testing.T, root string) []string {
	t.Helper()

	var files []string

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() {
			if skipDirs[entry.Name()] {
				return filepath.SkipDir
			}

			return nil
		}

		if !strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}

		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		files = append(files, filepath.ToSlash(relative))

		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}

	return files
}
