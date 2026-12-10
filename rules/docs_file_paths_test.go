package rules

import (
	"os"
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
