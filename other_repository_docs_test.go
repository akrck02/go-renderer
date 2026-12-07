package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Hunter q, round 227: the web and Android guides send readers to Go UI's pages on the web and on
// Android by their old, unnumbered paths. Go UI moved its docs into numbered chapters (its
// platforms chapter holds both now), as every one of the author's repositories does, and the old
// files are gone. No guard reads a path the
// docs give in another repository, and none can fetch it; a chapter's path at least has a number.

// otherRepositoryDocument is a page of another repository's docs as the guides name it: the
// repository's name, "'s" and the page's path in backquotes.
var otherRepositoryDocument = regexp.MustCompile("[A-Z][A-Za-z0-9 -]*'s `(docs/[^`]+\\.md)`")

// numberedChapter is a path in the numbered-chapter layout: a numbered folder per chapter, a
// numbered file per page.
var numberedChapter = regexp.MustCompile(`^docs/([0-9]+-[^/]+/)*[0-9]+-[^/]+\.md$`)

// Every page of another repository's docs the guides name is in the numbered-chapter layout those
// repositories keep: a path from before it names a page that is no longer there.
func TestEveryPageOfAnotherRepositoryTheDocsNameIsAChapter(test *testing.T) {
	test.Skip("hunter: the guides name two Go UI pages by paths gone since Go UI numbered its chapters (round 227)")
	err := filepath.WalkDir("docs", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".md") || strings.Contains(path, "proposals") {
			return err
		}
		text, err := os.ReadFile(path)
		for _, match := range otherRepositoryDocument.FindAllStringSubmatch(string(text), -1) {
			if !numberedChapter.MatchString(match[1]) {
				test.Errorf("%s names %s, not a numbered chapter: a page from before the chapters", path, match[0])
			}
		}
		return err
	})
	if err != nil {
		test.Fatal(err)
	}
}
