package feature_test

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"app/internal/docsaudit"
)

// minerSection and skillSection are the two parts of the guide this file reads
// as a list: the numbered rules, and the skills an agent loads.
const (
	minerSection = "## How the miner works"
	skillSection = "## Skills"
)

// numberedRule matches one item of the rule list, `1.` through `10.`, including
// `6a.` and `6b.`.
var numberedRule = regexp.MustCompile(`^(\d+[a-z]?)\. `)

// agentTextReport is where the audit writes its scorecard.
const agentTextReport = "docs/agent-text.md"

// TestTheAgentTextReportIsTheTextOnDisk guards the pair that a by-hand edit
// breaks: the report is a measurement, so the file on disk is only true when the
// tool says it today. A number typed into it by hand is a second copy of the
// text it measures, and it drifts at the next paragraph.
func TestTheAgentTextReportIsTheTextOnDisk(t *testing.T) {
	root := filepath.Join("..", "..")

	report, err := docsaudit.Measure(root)
	if err != nil {
		t.Fatalf("measure the agent text: %v", err)
	}

	onDisk, err := os.ReadFile(filepath.Join(root, agentTextReport))
	if err != nil {
		t.Fatalf("read %s: %v", agentTextReport, err)
	}

	if string(onDisk) != report.Text {
		t.Fatalf("%s is not what the tool prints: run `go run ./scripts/docsaudit -write` and commit the result", agentTextReport)
	}

	// The report is written into a public repository, so it names paths
	// relative to the checkout and never the directory the tool ran in.
	if strings.Contains(report.Text, root) || strings.Contains(report.Text, filepath.Join("..", "..")) {
		t.Errorf("%s names the working directory, which is a fact about this machine", agentTextReport)
	}
}

// TestTheAgentTextStaysInsideItsCeiling makes the ratchet in `docsaudit` bite.
// The ceilings are the size a reader pays for, so text that grows past them is a
// commit that has to delete a paragraph, lower a copy of a fact in code, or say
// in its message why the text is worth more than it was.
func TestTheAgentTextStaysInsideItsCeiling(t *testing.T) {
	report, err := docsaudit.Measure(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("measure the agent text: %v", err)
	}

	for _, line := range report.Overshoots() {
		t.Error(line)
	}
}

// TestTheAuditNamesTheParagraphsItRestates guards the prune's input. A count
// says where a second copy sits and nothing about which copy to delete, so the
// tool lists each paragraph with its file, its heading and the evidence that
// classified it: the identifiers code declares, or the test that exists. The
// evidence is read back against the paragraph here, so a reason the tool invents
// fails, and the listed text is the text a reader finds in the file.
func TestTheAuditNamesTheParagraphsItRestates(t *testing.T) {
	root := filepath.Join("..", "..")

	list, err := docsaudit.Restatements(root)
	if err != nil {
		t.Fatalf("list the restated paragraphs: %v", err)
	}

	if len(list) == 0 {
		t.Fatal("no paragraph restates code or a test, and the scorecard counts them: the list a prune reads is empty")
	}

	sources := map[string]string{}

	for _, r := range list {
		if r.Bytes != len(r.Text) || strings.TrimSpace(r.Text) == "" {
			t.Errorf("%s: a paragraph of %d bytes carries no text", r.Path, r.Bytes)
		}

		if r.Section == "" {
			t.Errorf("%s: %q sits under no heading", r.Path, r.Text)
		}

		for _, fact := range backticked.FindAllStringSubmatch(r.Reason, -1) {
			if !strings.Contains(r.Text, "`"+fact[1]+"`") {
				t.Errorf("%s: %q is restated because code declares `%s`, which the paragraph does not name", r.Path, r.Text, fact[1])
			}
		}

		if test, found := strings.CutPrefix(r.Reason, "the test "); found {
			if !strings.Contains(r.Text, strings.TrimSuffix(test, " exists")) {
				t.Errorf("%s: %q is restated because %s, which the paragraph does not name", r.Path, r.Text, r.Reason)
			}
		}

		if _, read := sources[r.Path]; !read {
			source, err := os.ReadFile(filepath.Join(root, r.Path))
			if err != nil {
				t.Fatalf("read %s: %v", r.Path, err)
			}

			sources[r.Path] = squash(string(source))
		}

		if !strings.Contains(sources[r.Path], squash(r.Text)) {
			t.Errorf("%s: the tool lists a paragraph the file does not hold: %q", r.Path, r.Text)
		}

		for _, part := range []string{r.Path, r.Section, r.Reason, r.Text} {
			if !strings.Contains(r.String(), part) {
				t.Errorf("%s: the printed line drops %q", r.Path, part)
			}
		}
	}
}

// squash collapses the whitespace of a text, so a paragraph a file wraps over
// several lines still matches itself.
func squash(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// TestEveryRuleInTheMinerSectionHasAGuard is the law of "How the miner works"
// checked against the list under it: a rule whose behavior no guard bullet names
// is a rule nothing enforces, and it reads as enforced. The bullet is the only
// copy of the link from a rule to its test.
func TestEveryRuleInTheMinerSectionHasAGuard(t *testing.T) {
	root := filepath.Join("..", "..")

	rules := sectionRules(t, root)
	if len(rules) == 0 {
		t.Fatalf("AGENTS.md has no numbered rules under %q", minerSection)
	}

	guarded := guardedRules(t, root)

	for _, rule := range rules {
		if !guarded[rule] {
			t.Errorf("AGENTS.md states rule %s, and no bullet in ## Guards starts with `Rule %s,`: name the test that fails when the rule breaks", rule, rule)
		}
	}
}

// TestEverySkillTheGuideNamesExists guards the two lists of skills, the one the
// guide names and the one on disk. A skill that is named but absent loads
// nothing, and one that exists but is unnamed is a skill nobody loads.
func TestEverySkillTheGuideNamesExists(t *testing.T) {
	root := filepath.Join("..", "..")

	named := sectionSkills(t, root)
	if len(named) == 0 {
		t.Fatalf("AGENTS.md names no skill under %q", skillSection)
	}

	onDisk := skillFolders(t, root)
	if len(onDisk) == 0 {
		t.Fatalf("no skill under .agents/skills: expected a SKILL.md per skill")
	}

	for _, skill := range named {
		if !onDisk[skill] {
			t.Errorf("AGENTS.md names the skill %s, and .agents/skills/%s/SKILL.md does not exist", skill, skill)
		}
	}

	for _, skill := range sortedKeys(onDisk) {
		if !contains(named, skill) {
			t.Errorf(".agents/skills/%s/SKILL.md exists, and %q does not name it: a skill an agent cannot find is a skill nobody loads", skill, skillSection)
		}
	}
}

// sectionRules lists the rule numbers of one section, in the order the guide
// states them.
func sectionRules(t *testing.T, root string) []string {
	t.Helper()

	var rules []string

	for _, line := range sectionLines(t, root, minerSection) {
		if match := numberedRule.FindStringSubmatch(line); match != nil {
			rules = append(rules, match[1])
		}
	}

	return rules
}

// guardedRules lists the rule numbers a Guards bullet names.
func guardedRules(t *testing.T, root string) map[string]bool {
	t.Helper()

	guarded := map[string]bool{}

	for _, line := range sectionLines(t, root, "## Guards") {
		if !strings.HasPrefix(line, "- Rule ") {
			continue
		}

		if rule, _, found := strings.Cut(strings.TrimPrefix(line, "- Rule "), ","); found {
			guarded[rule] = true
		}
	}

	return guarded
}

// sectionSkills lists the skill names one section links to, read from the first
// backticked word of each bullet.
func sectionSkills(t *testing.T, root string) []string {
	t.Helper()

	var skills []string

	for _, line := range sectionLines(t, root, skillSection) {
		if !strings.HasPrefix(line, "- ") {
			continue
		}

		if match := backticked.FindStringSubmatch(line); match != nil {
			skills = append(skills, match[1])
		}
	}

	return skills
}

// skillFolders lists the folders under .agents/skills that hold a SKILL.md.
func skillFolders(t *testing.T, root string) map[string]bool {
	t.Helper()

	found := map[string]bool{}

	matches, err := filepath.Glob(filepath.Join(root, ".agents", "skills", "*", "SKILL.md"))
	if err != nil {
		t.Fatalf("list the skills: %v", err)
	}

	for _, match := range matches {
		found[filepath.Base(filepath.Dir(match))] = true
	}

	return found
}

// sectionLines returns the lines of one `## ` section of AGENTS.md, without the
// heading, so a parser here reads the same text a reader does.
func sectionLines(t *testing.T, root, name string) []string {
	t.Helper()

	file, err := os.Open(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatalf("open AGENTS.md: %v", err)
	}
	defer file.Close()

	var lines []string

	inSection := false

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()

		switch {
		case line == name:
			inSection = true
		case inSection && strings.HasPrefix(line, "## "):
			inSection = false
		case inSection:
			lines = append(lines, line)
		}
	}

	if err := scanner.Err(); err != nil {
		t.Fatalf("scan AGENTS.md: %v", err)
	}

	if lines == nil {
		t.Fatalf("AGENTS.md has no %q section", name)
	}

	return lines
}

// sortedKeys keeps a reported list in one order, so a failure reads the same on
// every run.
func sortedKeys(set map[string]bool) []string {
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys
}

// contains reports whether a list holds a value.
func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}

	return false
}
