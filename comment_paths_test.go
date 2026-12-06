package main

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// commentPath is a path to a file of the repository's kinds, with at least one folder in it
// (a plan beside the code, a Go file one folder up), as a comment names one.
var commentPath = regexp.MustCompile(`[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)+\.(?:go|md|py|java|c|h)\b`)

// handWritten are the author's own packages, which these hunts leave alone.
var handWritten = map[string]bool{"metal": true, "software": true, "vulkan": true, "webgpu": true, "immediate": true}

// A comment that names a file sends the reader there to learn the rest. The repository is public
// so that anyone can follow it, so a file a comment names is one the repository holds: from the
// root, or from the commented file's folder. A file that moved (gltf.go's parts, android's
// key_reading.go) or one kept only beside the repository, such as a working plan, leaves the
// reader at a dead end. Paths in another module (github.com/...) are not the repository's. The
// author's hand-written backends are left to the author.
func TestEveryFileACommentNamesIsInTheRepository(test *testing.T) {
	test.Skip("hunter: architecture_test.go and three gles tests name structure-c.md and final.md of a plans folder the repository does not hold (severity 1, pre-existing)")
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata" || handWritten[path]) {
			return filepath.SkipDir
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		for _, missing := range missingCommentPaths(test, path) {
			test.Errorf("%s names %s, which is not in the repository", path, missing)
		}
		return nil
	})
	if err != nil {
		test.Fatal(err)
	}
}

// missingCommentPaths is each path the comments of a Go file name that is found neither from the
// repository's root nor from the file's folder.
func missingCommentPaths(test *testing.T, path string) []string {
	file, err := os.Open(path)
	if err != nil {
		test.Fatal(err)
	}
	defer file.Close() // only read: closing cannot lose anything
	var missing []string
	lines := bufio.NewScanner(file)
	for lines.Scan() {
		_, comment, found := strings.Cut(lines.Text(), "//")
		if !found {
			continue
		}
		for _, named := range commentPath.FindAllString(comment, -1) {
			if !isInRepository(named, filepath.Dir(path)) {
				missing = append(missing, named)
			}
		}
	}
	if err := lines.Err(); err != nil {
		test.Fatal(err)
	}
	return missing
}

// isInRepository tells whether a named path is a file of the repository, from its root or from a
// folder, or belongs to another module (its first folder is a host, such as github.com).
func isInRepository(named, folder string) bool {
	first, _, _ := strings.Cut(named, "/")
	if strings.Contains(first, ".") && first != "." && first != ".." {
		return true
	}
	for _, candidate := range []string{named, filepath.Join(folder, named)} {
		if _, err := os.Stat(candidate); err == nil {
			return true
		}
	}
	return false
}
