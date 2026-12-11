package feature_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// nodeVersionLine matches the line a workflow passes to actions/setup-node, so
// the value can be read whether the version sits under `with:` or inline.
var nodeVersionLine = regexp.MustCompile(`(?m)^\s*node-version:\s*(.+?)\s*$`)

// TestTheWorkflowsReadTheNodeVersionFromItsOneDeclaration guards the dev
// runtime against a second copy. The version is declared once, in package.json
// devEngines, and both workflows read it there: `chore(node)` moved the pin to
// 26.15.0 while the two workflows still asked for 26, so the runner installed
// 26.13.1, npm refused to run at all with EBADDEVENGINES, and every push from
// that commit on failed before the install step.
func TestTheWorkflowsReadTheNodeVersionFromItsOneDeclaration(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..")

	if pinnedNodeVersion(t, root) == "" {
		t.Fatalf("package.json declares no devEngines.runtime.version to read")
	}

	for _, path := range []string{
		filepath.Join(".github", "workflows", "ci.yml"),
		filepath.Join(".github", "workflows", "release.yml"),
	} {
		source := readWorkflow(t, root, path)

		if !strings.Contains(source, "actions/setup-node") {
			continue
		}

		// The declaration is what the runner installs, so it has to be read
		// from package.json rather than typed here.
		if !strings.Contains(source, ".devEngines.runtime.version") {
			t.Errorf("%s installs Node without reading package.json devEngines: the version would be a second copy", path)
		}

		values := nodeVersionLine.FindAllStringSubmatch(source, -1)
		if len(values) == 0 {
			t.Errorf("%s passes no node-version to actions/setup-node", path)
		}

		for _, value := range values {
			if !strings.HasPrefix(value[1], "${{") {
				t.Errorf(
					"%s writes the Node version %q by hand, and package.json devEngines already declares it: pass the step output instead",
					path, value[1])
			}
		}
	}
}

// pinnedNodeVersion reads the one declaration of the dev runtime.
func pinnedNodeVersion(t *testing.T, root string) string {
	t.Helper()

	contents, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		t.Fatalf("read package.json: %v", err)
	}

	var manifest struct {
		DevEngines struct {
			Runtime struct {
				Version string `json:"version"`
			} `json:"runtime"`
		} `json:"devEngines"`
	}

	if err := json.Unmarshal(contents, &manifest); err != nil {
		t.Fatalf("parse package.json: %v", err)
	}

	return manifest.DevEngines.Runtime.Version
}

func readWorkflow(t *testing.T, root, path string) string {
	t.Helper()

	contents, err := os.ReadFile(filepath.Join(root, path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return string(contents)
}
