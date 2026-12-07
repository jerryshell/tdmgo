package feature_test

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// rootViewFile is the template whose vite entries decide the asset URLs a page
// asks for. A build rewrites those URLs, so the page and the build are one fact.
const rootViewFile = "resources/views/app.html"

// viteEntry matches one `vite "..."` call in the root view.
var viteEntry = regexp.MustCompile(`\{\{vite\s+(?:"([^"]+)")`)

// manifestFile is where a production build records the files it wrote.
const manifestFile = "public/build/manifest.json"

// buildManifest is the shape a Vite manifest uses: one object per built file,
// keyed by its source path.
type buildManifest map[string]manifestEntry

// manifestEntry is the part of one manifest record this test reads.
type manifestEntry struct {
	File string `json:"file"`
}

// TestTheBuildOnDiskIsTheBuildThePageAsksFor guards the pair that a reload order
// breaks: a build rewrites every asset URL, and a process started before it keeps
// the manifest it read at boot. The page then asks for files that are no longer
// there, and every one answers 404 while the server reports itself healthy. A
// build is only half the change; the restart is the other half.
func TestTheBuildOnDiskIsTheBuildThePageAsksFor(t *testing.T) {
	root := filepath.Join("..", "..")

	// No build: a checkout that has not run `npm run build` serves its assets
	// from the dev server, so there is nothing to compare.
	if _, err := os.Stat(filepath.Join(root, manifestFile)); err != nil {
		t.Skip("no production build in public/build, so there is no manifest to compare")
	}

	manifest := readManifest(t, root)

	entries := viteEntries(t, root)
	if len(entries) == 0 {
		t.Fatalf("%s declares no vite entry", rootViewFile)
	}

	for _, entry := range entries {
		// A manifest keys its entries by source path, so the build that wrote it
		// covered this file. Matching the key and not the text matters: every
		// other entry names this one in its imports.
		if _, ok := manifest[entry]; !ok {
			t.Errorf("%s asks for %s, which %s does not build: run `npm run build`", rootViewFile, entry, manifestFile)
		}
	}

	// Every file the manifest names has to exist, or a page will ask for it.
	for _, entry := range manifest {
		if entry.File == "" {
			continue
		}

		if _, err := os.Stat(filepath.Join(root, "public", "build", entry.File)); err != nil {
			t.Errorf("%s names %s, which is not on disk: run `npm run build`", manifestFile, entry.File)
		}
	}
}

// readManifest parses the production build's manifest.
func readManifest(t *testing.T, root string) buildManifest {
	t.Helper()

	contents, err := os.ReadFile(filepath.Join(root, manifestFile))
	if err != nil {
		t.Fatalf("read %s: %v", manifestFile, err)
	}

	var manifest buildManifest
	if err := json.Unmarshal(contents, &manifest); err != nil {
		t.Fatalf("parse %s: %v", manifestFile, err)
	}

	return manifest
}

// viteEntries lists the entry points the root view loads.
func viteEntries(t *testing.T, root string) []string {
	t.Helper()

	file, err := os.Open(filepath.Join(root, rootViewFile))
	if err != nil {
		t.Fatalf("open %s: %v", rootViewFile, err)
	}
	defer file.Close()

	var entries []string

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		for _, match := range viteEntry.FindAllStringSubmatch(scanner.Text(), -1) {
			entries = append(entries, match[1])
		}
	}

	if err := scanner.Err(); err != nil {
		t.Fatalf("scan %s: %v", rootViewFile, err)
	}

	return entries
}
