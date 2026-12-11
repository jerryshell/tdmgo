// Package docsaudit measures the agent-facing text of this repository: every
// guide, every skill, and the claims inside them.
//
// The project law says a fact has one source, and this package asks the
// question the law cannot answer by itself: is a paragraph here the source of a
// fact, or a second copy of one that code, a test, or another file already
// holds? It reports three numbers per file, so a claim about the text is a
// number a check reads and not an opinion a reviewer writes:
//
//   - size: bytes, and the paragraphs that carry them.
//   - restated: a paragraph whose facts are already in code or a test.
//   - claim: a paragraph no check can hold, so it is text the file must earn.
//
// A restated paragraph is found by evidence, never by a list of prose someone
// maintains: a backticked identifier in it that code declares, or a test name it
// names that exists, is what a code comment states too. The audit is the input
// of a prune, and docs/agent-text.md is its output: run the tool, prune, run it
// again.
package docsaudit

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Budget holds the two ceilings on agent-facing text: its total, and the part
// no check can hold.
//
// The ceilings are a ratchet, not a target. Each is what the tree measured on
// the day it was last lowered, so a commit that adds a paragraph either deletes
// one or lowers a copy of a fact in code, and the text cannot creep back one
// paragraph at a time. A prune lowers a ceiling in its own commit. Lifting one
// takes a reason in the commit message, because a ceiling is the size of the
// text a reader pays for and the law of "one source of truth" applied to it.
//
// Header room is about a page. Inside it, a sentence is a choice; past it, a
// commit has to justify itself.
const (
	MaxBytes     = 74_000
	MaxUnchecked = 44_000
)

// Report is one measurement of the tree: the scorecard, and the two totals its
// budget check reads.
type Report struct {
	// Path is the guide the report is written to, relative to the root.
	Path      string
	Text      string
	Bytes     int
	Unchecked int
}

// Overshoots lists what a -check run prints, one line per exceeded budget. An
// empty list means the text is inside both.
func (r Report) Overshoots() []string {
	var out []string

	if r.Bytes > MaxBytes {
		out = append(out, fmt.Sprintf("agent text is %d bytes, over the %d byte budget: prune a paragraph or lower a copy in code", r.Bytes, MaxBytes))
	}

	if r.Unchecked > MaxUnchecked {
		out = append(out, fmt.Sprintf("%d bytes of agent text no check can hold, over the %d KiB budget: make the fact a test, a type, or a lint, or delete it", r.Unchecked, MaxUnchecked/1024))
	}

	return out
}

// Measure audits every agent-facing file under root and returns the scorecard.
// Every path in it is relative to root, so the report reads the same on any
// machine and in any checkout.
func Measure(root string) (Report, error) {
	docs, err := collect(root)
	if err != nil {
		return Report{}, err
	}

	declared := codeIdentifiers(root)
	tests := declaredTests(root)

	totalBytes, unchecked := 0, 0

	for _, d := range docs {
		classify(d, declared, tests)
		totalBytes += d.Bytes

		for _, p := range d.Paragraphs {
			if p.Kind == claim {
				unchecked += p.Bytes
			}
		}
	}

	return Report{
		Path:      "docs/agent-text.md",
		Text:      render(docs, totalBytes, unchecked),
		Bytes:     totalBytes,
		Unchecked: unchecked,
	}, nil
}

// doc is one agent-facing file and what it holds.
type doc struct {
	Path  string
	Bytes int
	// Paragraphs are the units the audit judges: a heading's body, a bullet,
	// or a table row. Blank lines and headings alone are structure, not facts.
	Paragraphs []paragraph
}

// paragraph is one unit of prose and the bucket it falls in.
type paragraph struct {
	Bytes   int
	Kind    string // restated, claim, or pointer
	Section string // the heading the paragraph sits under
	Text    string
}

const (
	// restated: code or a test already holds every fact in the paragraph.
	restated = "restated"
	// claim: a fact no check holds. It has to earn its place, so it is the
	// number the budget really governs.
	claim = "claim"
	// pointer: a path, a link, or a command. It is not prose that restates a
	// fact, and it is not a judgment either.
	pointer = "pointer"
)

var (
	backticked = regexp.MustCompile("`([^`]+)`")
	heading    = regexp.MustCompile(`^#{1,6} `)
	bullet     = regexp.MustCompile(`^\s*[-*] |^\s*\d+[a-z]?\. |^\|`)
	testName   = regexp.MustCompile(`\bTest[A-Za-z0-9_]+\b`)
	// identifier is a word shaped like a name code would declare: it has a
	// lower-case letter and no space, and it is not a path or a URL.
	identifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)?$`)
)

// collect reads every agent-facing file: the root guide, the README, and each
// skill under `.agents/skills`. The list is discovered, so a new skill is
// audited the moment it lands, with no second list to keep.
func collect(root string) ([]*doc, error) {
	paths := []string{"AGENTS.md", "README.md"}

	skills, err := filepath.Glob(filepath.Join(root, ".agents", "skills", "*", "SKILL.md"))
	if err != nil {
		return nil, err
	}

	sort.Strings(skills)

	for _, skill := range skills {
		relative, err := filepath.Rel(root, skill)
		if err != nil {
			return nil, err
		}

		paths = append(paths, filepath.ToSlash(relative))
	}

	docs := make([]*doc, 0, len(paths))

	for _, path := range paths {
		source, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			return nil, err
		}

		docs = append(docs, &doc{Path: path, Bytes: len(source), Paragraphs: split(string(source))})
	}

	sort.Slice(docs, func(i, j int) bool { return docs[i].Bytes > docs[j].Bytes })

	return docs, nil
}

// split cuts a file into the units the audit judges. A heading starts a
// paragraph, and a continuation line of a bullet belongs to that bullet, so a
// fact that wraps is still one fact.
func split(source string) []paragraph {
	var paragraphs []paragraph

	var current strings.Builder

	section := ""

	flush := func() {
		if text := strings.TrimSpace(current.String()); text != "" {
			paragraphs = append(paragraphs, paragraph{Bytes: len(text), Kind: "", Section: section, Text: text})
		}

		current.Reset()
	}

	scanner := bufio.NewScanner(strings.NewReader(source))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()

		switch {
		case strings.TrimSpace(line) == "":
			flush()
		case heading.MatchString(line):
			flush()

			section = strings.TrimSpace(strings.TrimLeft(line, "#"))
		case bullet.MatchString(line):
			flush()

			current.WriteString(line)
		default:
			if current.Len() > 0 {
				current.WriteString(" ")
			}

			current.WriteString(line)
		}
	}

	flush()

	return paragraphs
}

// Restatement is one paragraph whose facts code or a test already holds, and
// the evidence that decided it.
//
// A count says where a copy sits and nothing about which copy to delete, so the
// prune reads this list: file, heading, evidence and the paragraph itself. The
// evidence is the reason and never a judgment beside it, because "this looks
// redundant" is not something a reviewer can check and "code declares `Foo`"
// is.
type Restatement struct {
	Path    string
	Section string
	Bytes   int
	// Reason is the evidence: the identifiers code declares in the paragraph,
	// or the test it names. It is empty for no paragraph this list holds.
	Reason string
	Text   string
}

// String is one restatement as a line the prune can read and quote: where the
// paragraph sits, what holds its facts already, then the paragraph.
func (r Restatement) String() string {
	return fmt.Sprintf("%s, under %q (%d bytes): %s\n\t%s", r.Path, r.Section, r.Bytes, r.Reason, r.Text)
}

// Restatements lists every paragraph of the tree whose facts code or a test
// already holds, in the order the files are audited.
//
// It reads the same evidence Measure counts, so a prune that deletes these
// paragraphs and a report that counts them cannot disagree.
func Restatements(root string) ([]Restatement, error) {
	docs, err := collect(root)
	if err != nil {
		return nil, err
	}

	declared := codeIdentifiers(root)
	tests := declaredTests(root)

	var out []Restatement

	for _, d := range docs {
		for _, p := range d.Paragraphs {
			kind, reason := judge(p.Text, declared, tests)
			if kind != restated {
				continue
			}

			out = append(out, Restatement{Path: d.Path, Section: p.Section, Bytes: p.Bytes, Reason: reason, Text: p.Text})
		}
	}

	return out, nil
}

// classify puts every paragraph of one file in a bucket.
func classify(d *doc, declared map[string]bool, tests map[string]bool) {
	for i := range d.Paragraphs {
		d.Paragraphs[i].Kind = bucket(d.Paragraphs[i].Text, declared, tests)
	}
}

// bucket decides whether a paragraph's facts already have a home elsewhere, or
// whether the paragraph is the home.
func bucket(text string, declared, tests map[string]bool) string {
	kind, _ := judge(text, declared, tests)

	return kind
}

// judge buckets one paragraph and returns the evidence for a restated one. The
// reason is returned beside the kind rather than recomputed, so the report and
// the prune read one decision.
func judge(text string, declared, tests map[string]bool) (string, string) {
	names := 0
	known := 0
	paths := 0
	prose := 0

	var evidence []string

	for _, fact := range backticked.FindAllStringSubmatch(text, -1) {
		value := strings.TrimSuffix(fact[1], "()")

		switch {
		case strings.Contains(value, "/") || strings.Contains(value, "://") || strings.Contains(value, " "):
			paths++
		case declared[value] || declared[strings.ToLower(value)]:
			known++
			names++

			if !contains(evidence, value) {
				evidence = append(evidence, value)
			}
		case identifier.MatchString(value):
			names++
		default:
			prose++
		}
	}

	for _, match := range testName.FindAllString(text, -1) {
		if tests[match] {
			return restated, "the test " + match + " exists"
		}
	}

	// A paragraph whose facts are all names code declares is a comment code
	// already carries. A paragraph with no identifier at all is a judgment
	// call, which is the text that has to earn its context window.
	if names == 0 && paths > 0 && prose == 0 {
		return pointer, ""
	}

	if known > 0 && known == names && names > 0 {
		return restated, "code declares `" + strings.Join(evidence, "`, `") + "`"
	}

	return claim, ""
}

// contains reports whether a list holds a value, in the order it was added.
func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}

	return false
}

// codeIdentifiers indexes the identifiers this module declares: a const, a var,
// a type, a function, a field, a key, a setting name. Code is the source those
// identifiers belong to, so a paragraph built of them restates it.
func codeIdentifiers(root string) map[string]bool {
	declared := map[string]bool{}

	declaration := regexp.MustCompile(`\b(?:const|var|type|func|func \()\s+([A-Za-z_][A-Za-z0-9_]*)`)
	// field, key and tag: `Key string`, `"key":`, and a migration column.
	member := regexp.MustCompile(`(?m)^\s*([A-Za-z_][A-Za-z0-9_]*)\s+[A-Za-z_\[\*]`)
	key := regexp.MustCompile(`"([a-z][a-z0-9_]+)"\s*:`)

	walk(root, func(path string, source string) {
		for _, match := range declaration.FindAllStringSubmatch(source, -1) {
			declared[match[1]] = true
		}

		if !strings.HasSuffix(path, ".go") {
			return
		}

		for _, match := range member.FindAllStringSubmatch(source, -1) {
			declared[match[1]] = true
		}

		for _, match := range key.FindAllStringSubmatch(source, -1) {
			declared[match[1]] = true
		}
	})

	return declared
}

// declaredTests indexes every Go test function, because a guard bullet names one.
func declaredTests(root string) map[string]bool {
	declared := map[string]bool{}

	test := regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]+)\(`)

	walk(root, func(path string, source string) {
		if !strings.HasSuffix(path, "_test.go") {
			return
		}

		for _, match := range test.FindAllStringSubmatch(source, -1) {
			declared[match[1]] = true
		}
	})

	return declared
}

// walk visits every source file that can declare a fact. Vendored code and the
// build output are not this repository's facts.
func walk(root string, visit func(path, source string)) {
	skip := map[string]bool{
		"node_modules": true, ".git": true, "storage": true, "public": true,
		"vendor": true, "dist": true, ".agents": true, "docs": true,
	}

	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}

		if entry.IsDir() {
			if skip[entry.Name()] {
				return filepath.SkipDir
			}

			return nil
		}

		switch filepath.Ext(path) {
		case ".go", ".ts", ".tsx", ".json":
		default:
			return nil
		}

		source, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		relative, err := filepath.Rel(root, path)
		if err == nil {
			path = filepath.ToSlash(relative)
		}

		visit(path, string(source))

		return nil
	})
}

// render prints the scorecard: the size of each file, and what its paragraphs
// restate, point at, or claim.
func render(docs []*doc, totalBytes, unchecked int) string {
	var out strings.Builder

	fmt.Fprintf(&out, "# The agent text, measured\n\n")
	fmt.Fprintf(&out, "Generated by `go run ./scripts/docsaudit`. Do not edit by hand: the numbers are the point.\n\n")
	fmt.Fprintf(&out, "Text has two destinations. A paragraph whose facts code, a test or another file already holds is a second copy, and the fix is to delete it. A paragraph no check can hold is a claim: it has to earn its context window. This file counts both, so a prune is a diff in these numbers.\n\n")
	fmt.Fprintf(&out, "| File | Bytes | Paragraphs | Restated | Pointer | Claim |\n")
	fmt.Fprintf(&out, "| --- | ---: | ---: | ---: | ---: | ---: |\n")

	for _, d := range docs {
		counts := bucketCounts(d)

		fmt.Fprintf(&out, "| `%s` | %d | %d | %d | %d | %d |\n",
			d.Path, d.Bytes, len(d.Paragraphs), counts[restated], counts[pointer], counts[claim])
	}

	fmt.Fprintf(&out, "\n**%d bytes of agent-facing text, %d of them a claim no check holds (%d%%).**\n",
		totalBytes, unchecked, percent(unchecked, totalBytes))

	renderVerdict(&out, docs, totalBytes, unchecked)

	fmt.Fprintf(&out, "\n## Where the claim bytes sit\n\n")
	fmt.Fprintf(&out, "A section is a heading and the paragraphs under it. The number is what a prune of that section would delete, so it is the size of the diff, not a count of anything a person has to read.\n\n")
	fmt.Fprintf(&out, "| File | Section | Claim bytes |\n")
	fmt.Fprintf(&out, "| --- | --- | ---: |\n")

	for _, d := range docs {
		for _, row := range sectionClaims(d) {
			fmt.Fprintf(&out, "| `%s` | %s | %d |\n", d.Path, row.Section, row.Bytes)
		}
	}

	return out.String()
}

// sectionRow is one line of the section table: a heading's claim bytes.
type sectionRow struct {
	Section string
	Bytes   int
}

// sectionClaims sums the claim bytes of each section, largest first. It reports
// sizes and no text, so the report never becomes a second copy of the guide.
func sectionClaims(d *doc) []sectionRow {
	rows := map[string]int{}

	for _, p := range d.Paragraphs {
		if p.Kind == claim {
			rows[p.Section] += p.Bytes
		}
	}

	order := make([]sectionRow, 0, len(rows))

	for section, bytes := range rows {
		order = append(order, sectionRow{Section: section, Bytes: bytes})
	}

	// Two sections of equal size are ordered by name, because the rows below
	// are read from a map: without a second key the report would print one run's
	// order and fail the test that compares it with the file on disk.
	sort.Slice(order, func(i, j int) bool {
		if order[i].Bytes != order[j].Bytes {
			return order[i].Bytes > order[j].Bytes
		}

		return order[i].Section < order[j].Section
	})

	return order
}

// renderVerdict states whether a fix is needed, and which one, from the two
// numbers the budget check reads. A restated paragraph is the prune's input, not
// a verdict of its own: the count says where a copy sits, the budget says when
// the tree has to act.
func renderVerdict(out *strings.Builder, docs []*doc, totalBytes, unchecked int) {
	fmt.Fprintf(out, "\n## What to fix\n\n")

	restatedTotal := 0
	for _, d := range docs {
		restatedTotal += bucketCounts(d)[restated]
	}

	if over := (Report{Bytes: totalBytes, Unchecked: unchecked}).Overshoots(); len(over) > 0 {
		fmt.Fprintf(out, "A fix is needed. %d of %d paragraphs restate code or a test, which is the prune's input.\n\n", restatedTotal, totalParagraphs(docs))

		for _, line := range over {
			fmt.Fprintf(out, "- %s\n", line)
		}

		return
	}

	fmt.Fprintf(out, "Inside the ceiling, so no file has to change today. %d of %d paragraphs restate code or a test, and %d%% of the bytes are a claim no check holds. Both numbers are the prune's input: the rest is decided by whether a claim earns its context window, not by this file.\n",
		restatedTotal, totalParagraphs(docs), percent(unchecked, totalBytes))
}

// totalParagraphs counts the paragraphs of every audited file.
func totalParagraphs(docs []*doc) int {
	total := 0

	for _, d := range docs {
		total += len(d.Paragraphs)
	}

	return total
}

// bucketCounts counts one file's paragraphs per bucket.
func bucketCounts(d *doc) map[string]int {
	counts := map[string]int{}

	for _, p := range d.Paragraphs {
		counts[p.Kind]++
	}

	return counts
}

func percent(part, whole int) int {
	if whole == 0 {
		return 0
	}

	return part * 100 / whole
}
