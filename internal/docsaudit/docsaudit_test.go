package docsaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tests here pin the bucket that separates a paragraph a check reads from a
// paragraph a prune may take. The evidence is a test name: it is a function, so
// code declares it, and the tool must still not read it as a copy of a fact.

// TestAGuardBulletIsAContractNotARestatement reads the guards list out of the
// guide, because that list is the input of two tests: the walk of the rules, and
// the check that every name in it still exists. A bullet is the source of the
// link from a rule to its test, so a prune that trusts the audit to call it a
// copy deletes the list a check reads and breaks the build.
func TestAGuardBulletIsAContractNotARestatement(t *testing.T) {
	root := filepath.Join("..", "..")

	docs, err := collect(root)
	if err != nil {
		t.Fatalf("collect the agent text: %v", err)
	}

	declared := codeIdentifiers(root)
	tests := declaredTests(root)

	bullets := 0

	for _, d := range docs {
		for _, p := range d.Paragraphs {
			if p.Section != "Guards" || !strings.HasPrefix(p.Text, "- ") {
				continue
			}

			bullets++

			if kind, reason := judge(p.Text, declared, tests); kind != contract {
				t.Errorf("AGENTS.md: the guards bullet %q is %q (%s), and two tests read that list as their own input", p.Text, kind, reason)
			}
		}
	}

	if bullets == 0 {
		t.Fatal("AGENTS.md has no guards bullet: the list this test reads as its input is gone")
	}
}

// TestATestNameIsNotACopyOfTheFactItHolds states the rule in its smallest
// shape: prose that names one existing test is a contract, because the test is
// the reader of the paragraph rather than a second copy of it.
func TestATestNameIsNotACopyOfTheFactItHolds(t *testing.T) {
	root := filepath.Join("..", "..")

	declared := codeIdentifiers(root)
	tests := declaredTests(root)

	const name = "TestEachAccountStartsAtItsOwnOffset"

	if !tests[name] {
		t.Fatalf("no test named %s: this test reads a name the tree holds", name)
	}

	text := "The accounts of one install do not start their refresh in the same second, and `" + name + "` fails when they do."

	if kind, reason := judge(text, declared, tests); kind != contract {
		t.Fatalf("a paragraph naming the test %s is %q (%s): a test name is a reference to the check, not a copy of the fact", name, kind, reason)
	}
}

// TestTheClaimBytesDoNotMoveForATestName is the trap the fourth bucket closes.
// The budget governs the bytes no check holds, so a paragraph that names a test
// and one that does not must not count the same: the named one is checked, the
// unnamed one is a claim. The control below is the same paragraph with the name
// taken out, so a tool that could not see a claim at all fails this test instead
// of passing both halves.
func TestTheClaimBytesDoNotMoveForATestName(t *testing.T) {
	const (
		name    = "TestAParagraphNamingATestKeepsItsBytes"
		guarded = "- Rule 1, a paragraph that names a test is checked by it: `" + name + "`.\n"
		claimed = "- Rule 1, a paragraph that names a test is checked by it.\n"
	)

	if got := measureBullet(t, name, guarded); got != 0 {
		t.Errorf("a paragraph naming the test %s costs %d claim bytes, and a check holds it", name, got)
	}

	if got := measureBullet(t, name, claimed); got == 0 {
		t.Error("a paragraph naming no test costs no claim bytes, so this measurement cannot see a claim")
	}
}

// measureBullet builds the smallest tree the audit reads, holding one paragraph
// of the guide and a test file that declares name, and returns the claim bytes
// the audit counts.
func measureBullet(t *testing.T, name, paragraph string) int {
	t.Helper()

	root := t.TempDir()

	files := map[string]string{
		"AGENTS.md":     paragraph,
		"README.md":     "",
		"miner_test.go": "package miner\n\nimport \"testing\"\n\nfunc " + name + "(t *testing.T) {}\n",
	}

	for path, body := range files {
		if err := os.WriteFile(filepath.Join(root, path), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	report, err := Measure(root)
	if err != nil {
		t.Fatalf("measure the tree: %v", err)
	}

	if report.Bytes == 0 {
		t.Fatal("the audit read no text: the tree it measures is empty")
	}

	return report.Unchecked
}
