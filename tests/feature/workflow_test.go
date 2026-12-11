package feature_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// nodeVersionLine matches the line a workflow passes to actions/setup-node, so
// the version can be read whether it sits under `with:` or inline.
var nodeVersionLine = regexp.MustCompile(`(?m)^\s*node-version:\s*(.+?)\s*$`)

// versionClause matches one alternative of an npm range: an operator and a
// version, where the minor and the patch may be left out.
var clausePattern = regexp.MustCompile(`^(\^|~|>=|>|<=|<|=)?\s*(\d+)(?:\.(\d+))?(?:\.(\d+))?$`)

// TestTheWorkflowsRunANodeTheProjectSupports guards the workflows against a
// Node the project does not claim. The version a contributor may use is
// declared once, in package.json engines.node; a workflow names a version of
// its own, and this test holds the two together. The pin that used to sit in
// devEngines is gone: it repeated the range, it failed on the patch number
// rather than the major one, and it blocked `npm ci`, which is the command that
// repairs a checkout.
func TestTheWorkflowsRunANodeTheProjectSupports(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..")
	supported := nodeRange(t, root)

	for _, path := range []string{
		filepath.Join(".github", "workflows", "ci.yml"),
		filepath.Join(".github", "workflows", "release.yml"),
	} {
		contents, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}

		source := string(contents)
		if !strings.Contains(source, "actions/setup-node") {
			continue
		}

		values := nodeVersionLine.FindAllStringSubmatch(source, -1)
		if len(values) == 0 {
			t.Errorf("%s passes no node-version to actions/setup-node", path)
		}

		for _, value := range values {
			if !supported.allows(parseVersion(t, value[1])) {
				t.Errorf(
					"%s runs Node %q, which package.json engines.node (%s) leaves out",
					path, value[1], supported)
			}
		}
	}
}

// nodeRange reads the one declaration of the Node a contributor may use.
func nodeRange(t *testing.T, root string) versionRange {
	t.Helper()

	contents, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		t.Fatalf("read package.json: %v", err)
	}

	var manifest struct {
		Engines struct {
			Node string `json:"node"`
		} `json:"engines"`
	}

	if err := json.Unmarshal(contents, &manifest); err != nil {
		t.Fatalf("parse package.json: %v", err)
	}

	if manifest.Engines.Node == "" {
		t.Fatalf("package.json declares no engines.node")
	}

	clauses := make([]versionClause, 0, 4)

	for _, alternative := range strings.Split(manifest.Engines.Node, "||") {
		match := clausePattern.FindStringSubmatch(strings.TrimSpace(alternative))
		if match == nil {
			// A shape this test does not read is a reason to fix the test, not
			// a reason to pass: an unread range would allow anything.
			t.Fatalf("engines.node names a version this test cannot read: %q", alternative)
		}

		clauses = append(clauses, versionClause{
			operator: match[1],
			version:  version{major: atoi(t, match[2]), minor: atoi(t, match[3]), patch: atoi(t, match[4])},
		})
	}

	return versionRange{clauses: clauses, text: manifest.Engines.Node}
}

func atoi(t *testing.T, value string) int {
	t.Helper()

	if value == "" {
		return 0
	}

	number, err := strconv.Atoi(value)
	if err != nil {
		t.Fatalf("read a version number: %v", err)
	}

	return number
}

// parseVersion reads a version a workflow names, which may be a bare major.
func parseVersion(t *testing.T, value string) version {
	t.Helper()

	match := clausePattern.FindStringSubmatch(strings.TrimSpace(value))
	if match == nil || match[1] != "" {
		t.Fatalf("a workflow names a Node version this test cannot read: %q", value)
	}

	return version{major: atoi(t, match[2]), minor: atoi(t, match[3]), patch: atoi(t, match[4])}
}

type version struct {
	major, minor, patch int
}

func (v version) atLeast(other version) bool {
	if v.major != other.major {
		return v.major > other.major
	}

	if v.minor != other.minor {
		return v.minor > other.minor
	}

	return v.patch >= other.patch
}

func (v version) below(other version) bool {
	return !v.atLeast(other)
}

type versionClause struct {
	operator string
	version  version
}

// admits reports whether one alternative of the range covers the version.
func (c versionClause) admits(v version) bool {
	switch c.operator {
	case "", "=":
		return v == c.version
	case ">=":
		return v.atLeast(c.version)
	case ">":
		return v.atLeast(c.version) && v != c.version
	case "<":
		return v.below(c.version)
	case "<=":
		return v.below(c.version) || v == c.version
	case "~":
		return v.atLeast(c.version) && v.major == c.version.major && v.minor == c.version.minor
	case "^":
		// A caret holds the leftmost non-zero number, which for a major of at
		// least one is the major alone.
		return v.atLeast(c.version) && v.major == c.version.major
	default:
		return false
	}
}

type versionRange struct {
	clauses []versionClause
	text    string
}

func (r versionRange) allows(v version) bool {
	for _, clause := range r.clauses {
		if clause.admits(v) {
			return true
		}
	}

	return false
}

func (r versionRange) String() string {
	return fmt.Sprintf("%q", r.text)
}
