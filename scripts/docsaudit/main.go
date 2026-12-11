package main

// docsaudit measures the agent-facing text of this repository and writes the
// scorecard to docs/agent-text.md. The measurement is internal/docsaudit; this
// file is the command line around it.
//
//	go run ./scripts/docsaudit            print the report
//	go run ./scripts/docsaudit -restated print the prune's list: the paragraphs code already holds
//	go run ./scripts/docsaudit -check    fail when the text grows past its budget
//	go run ./scripts/docsaudit -write    write the report to its file
import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"app/internal/docsaudit"
)

func main() {
	check := flag.Bool("check", false, "fail when the text grows past its budget")
	out := flag.String("out", "", "write the report to this file instead of stdout")
	restated := flag.Bool("restated", false, "print the prune's list: every paragraph code already holds, with the evidence. A contract is not in it")
	write := flag.Bool("write", false, "write the report to its own path, docs/agent-text.md")
	flag.Parse()

	root, err := repoRoot()
	if err != nil {
		fatal(err)
	}

	if *restated {
		list, err := docsaudit.Restatements(root)
		if err != nil {
			fatal(err)
		}

		for _, r := range list {
			fmt.Println(r)
			fmt.Println()
		}

		fmt.Printf("%d paragraphs whose facts code already holds, %d bytes\n", len(list), restatedBytes(list))

		return
	}

	report, err := docsaudit.Measure(root)
	if err != nil {
		fatal(err)
	}

	switch {
	case *write:
		if err := os.WriteFile(filepath.Join(root, report.Path), []byte(report.Text), 0o644); err != nil {
			fatal(err)
		}
	case *out != "":
		if err := os.WriteFile(filepath.Join(root, *out), []byte(report.Text), 0o644); err != nil {
			fatal(err)
		}
	default:
		fmt.Print(report.Text)
	}

	if !*check {
		return
	}

	overshoots := report.Overshoots()
	for _, line := range overshoots {
		fmt.Fprintln(os.Stderr, line)
	}

	if len(overshoots) > 0 {
		os.Exit(1)
	}
}

// repoRoot walks up from the working directory to the module root, so the tool
// runs from the checkout and from a subdirectory alike.
func repoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no go.mod above %s", dir)
		}

		dir = parent
	}
}

// restatedBytes sums the paragraphs of one list, so the prune knows the size of
// the diff before it starts.
func restatedBytes(list []docsaudit.Restatement) int {
	total := 0

	for _, r := range list {
		total += r.Bytes
	}

	return total
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
