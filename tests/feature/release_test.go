package feature_test

import (
	"os"
	"os/exec"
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

// TestTheChangelogNamesOnlyReleasedVersions checks that a version number in the
// changelog names a tag that exists. A version is a release, and a section for
// a release that never happened tells a reader they can upgrade to something
// they cannot download. Work that is not released yet belongs under
// "Unreleased", which this test does not read.
func TestTheChangelogNamesOnlyReleasedVersions(t *testing.T) {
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

	// Every version must be a tag. A shallow clone has no tags, so the check
	// reports nothing rather than failing a checkout that cannot answer.
	tags := gitTags(t, root)
	if len(tags) == 0 {
		t.Skip("no tags in this checkout, so the changelog cannot be compared with them")
	}

	for _, match := range matches {
		if !tags[match[1]] {
			t.Errorf("CHANGELOG.md has a section for %s, which is not a tag", match[1])
		}
	}
}

// gitTags reports the tags this checkout knows, keyed by name.
func gitTags(t *testing.T, root string) map[string]bool {
	t.Helper()

	out, err := exec.Command("git", "-C", root, "tag", "--list").Output()
	if err != nil {
		t.Skipf("git tag failed, so the changelog cannot be compared with the tags: %v", err)
	}

	tags := map[string]bool{}

	for _, line := range strings.Split(string(out), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			tags[name] = true
		}
	}

	return tags
}
