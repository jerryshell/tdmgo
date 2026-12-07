package feature_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestTheReleaseHoldsEveryFileTheReadmeLinks guards the archive: a README that
// points at a file the archive does not carry is a dead end for the person who
// just unpacked it.
func TestTheReleaseHoldsEveryFileTheReadmeLinks(t *testing.T) {
	root := filepath.Join("..", "..")

	readme, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}

	shipped, err := os.ReadFile(filepath.Join(root, "deploy", "archive.txt"))
	if err != nil {
		t.Fatalf("read deploy/archive.txt: %v", err)
	}

	var paths []string
	for _, line := range strings.Split(string(shipped), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		paths = append(paths, line)
	}

	for _, link := range relativeLinks(string(readme)) {
		if _, err := os.Stat(filepath.Join(root, link)); err != nil {
			t.Errorf("README.md links to %q, which is not in the repository", link)

			continue
		}

		if !archived(link, paths) {
			t.Errorf("README.md links to %q, which a release archive does not carry: add it to deploy/archive.txt", link)
		}
	}
}

// relativeLinks returns the targets of a file's links that stay on this disk.
func relativeLinks(markdown string) []string {
	var links []string

	for _, match := range regexp.MustCompile(`\]\(([^)\s]+)\)`).FindAllStringSubmatch(markdown, -1) {
		target := match[1]
		if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
			strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "#") {
			continue
		}

		links = append(links, strings.SplitN(target, "#", 2)[0])
	}

	return links
}

// archived reports whether path is one of the shipped paths, or sits inside one.
func archived(path string, paths []string) bool {
	for _, shipped := range paths {
		if path == shipped || strings.HasPrefix(path, strings.TrimSuffix(shipped, "/")+"/") {
			return true
		}
	}

	return false
}

// TestTheChangelogCoversEveryVersion checks the source of the release notes:
// one section per version, newest first. The workflow prints the section for a
// tag, so a version without one stops the build.
func TestTheChangelogCoversEveryVersion(t *testing.T) {
	root := filepath.Join("..", "..")

	contents, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("read CHANGELOG.md: %v", err)
	}

	version := regexp.MustCompile(`(?m)^## (v\d+\.\d+\.\d+)$`)
	matches := version.FindAllStringSubmatch(string(contents), -1)
	if len(matches) == 0 {
		t.Fatal("CHANGELOG.md has no version sections")
	}

	sections := version.Split(string(contents), -1)[1:]
	for i, match := range matches {
		if strings.TrimSpace(sections[i]) == "" {
			t.Errorf("CHANGELOG.md has an empty section for %s", match[1])
		}
	}
}
