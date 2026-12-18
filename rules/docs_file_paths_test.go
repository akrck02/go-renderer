package rules

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// guideFilePath is a file of the repository as a guide writes it in backticks: at least one folder,
// then a file of the kinds the repository holds (`platform/nintendo3ds/split.go`).
var guideFilePath = regexp.MustCompile("`([a-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)+\\.(?:go|pica|md|py|java|c|h))`")

// otherRepository is what a guide writes before a file of another repository: its name and "'s ".
const otherRepository = "'s "

// A guide that names a file sends the reader there, and a package that moves leaves the old path in
// the prose: nothing builds the docs. Every file of the repository a guide names, from the root, is
// there. A file of another repository is written after its name ("Go UI's `docs/...`"), and is
// not read.
func TestEveryFileTheGuidesNameIsInTheRepository(test *testing.T) {
	for _, page := range guidePages(test) {
		text, err := os.ReadFile(page)
		if err != nil {
			test.Fatal(err)
		}
		for _, missing := range missingFilesOn(string(text)) {
			test.Errorf("%s names %s, which is not in the repository", page, missing)
		}
	}
}

// missingFilesOn are the repository's files a page names that are not there.
func missingFilesOn(page string) []string {
	var missing []string
	for _, found := range guideFilePath.FindAllStringSubmatchIndex(page, -1) {
		if strings.HasSuffix(page[:found[0]], otherRepository) {
			continue
		}
		path := page[found[2]:found[3]]
		if _, err := os.Stat(path); err != nil {
			missing = append(missing, path)
		}
	}
	return missing
}

// guideFolderPath is a path as a guide writes it in backticks, from the root or after "./", with at
// least one folder and no extension needed (`platform/android/internal/deadkeys`, `cmd/*3ds`).
var guideFolderPath = regexp.MustCompile("`(?:\\./)?([a-z0-9_-]+(?:/[A-Za-z0-9_.*-]+)+)/?`")

// A guide that names a folder of the repository (a package, a program, a page's folder) sends the
// reader there, as one that names a file does. A path counts as the repository's when its first
// folder is one at the root; others are a standard library package (`log/slog`), a module
// (`golang.org/x/image`) or a MIME type (`image/png`). A star stands for any part of a name.
func TestEveryFolderTheGuidesNameIsInTheRepository(test *testing.T) {
	for _, page := range guidePages(test) {
		text, err := os.ReadFile(page)
		if err != nil {
			test.Fatal(err)
		}
		for _, missing := range missingFoldersOn(test, string(text)) {
			test.Errorf("%s names %s, which is not in the repository", page, missing)
		}
	}
}

// missingFoldersOn are the repository's paths a page names that match nothing.
func missingFoldersOn(test *testing.T, page string) []string {
	test.Helper()
	var missing []string
	for _, found := range guideFolderPath.FindAllStringSubmatchIndex(page, -1) {
		path := page[found[2]:found[3]]
		root, _, _ := strings.Cut(path, "/")
		if strings.HasSuffix(page[:found[0]], otherRepository) || !isRootFolder(root) {
			continue
		}
		if matches, err := filepath.Glob(path); err != nil || len(matches) == 0 {
			missing = append(missing, path)
		}
	}
	return missing
}

// isRootFolder tells whether a name is a folder at the repository's root.
func isRootFolder(name string) bool {
	information, err := os.Stat(name)
	return err == nil && information.IsDir()
}
