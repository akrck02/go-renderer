package rules

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

// A reader who follows a link of the README or of docs/ lands on the file it names, and on the
// heading its #part names: a page renamed, split or moved (troubleshooting became a folder) must
// take its links with it. Links to sites (https:, mailto:) are not followed.

// markdownLink is a link's target in Markdown, [text](target); htmlLink is one in HTML,
// src="target" or srcset="target".
var (
	markdownLink = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	htmlLink     = regexp.MustCompile(`(?:src|srcset|href)="([^"]+)"`)
	siteLink     = regexp.MustCompile(`^[a-z]+:`)
	headingLine  = regexp.MustCompile(`(?m)^#+\s+(.*)$`)
	codeBlock    = regexp.MustCompile("(?s)```.*?```")
	inlineCode   = regexp.MustCompile("`[^`\n]*`")
)

func TestEveryRelativeLinkOfTheDocsLeadsSomewhere(test *testing.T) {
	for _, page := range linkedPages(test) {
		for _, target := range linkTargets(readText(test, page)) {
			if problem := brokenLink(test, page, target); problem != "" {
				test.Errorf("%s links to %s: %s", page, target, problem)
			}
		}
	}
}

// The check itself must see a link to a file that is not there, and one to a missing heading.
func TestABrokenLinkIsSeen(test *testing.T) {
	if brokenLink(test, "README.md", "docs/no-such-page.md") == "" {
		test.Error("a link to a missing page passed")
	}
	if brokenLink(test, "README.md", "docs/1-overview.md#no-such-heading") == "" {
		test.Error("a link to a missing heading passed")
	}
	if problem := brokenLink(test, "README.md", "docs/1-overview.md"); problem != "" {
		test.Errorf("a link to the overview failed: %s", problem)
	}
}

// linkedPages are the README and every Markdown page of docs/.
func linkedPages(test *testing.T) []string {
	pages := []string{"README.md"}
	err := filepath.WalkDir("docs", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".md") {
			pages = append(pages, path)
		}
		return err
	})
	if err != nil {
		test.Fatal(err)
	}
	return pages
}

// linkTargets are a page's relative link targets, outside code.
func linkTargets(text string) []string {
	text = inlineCode.ReplaceAllString(codeBlock.ReplaceAllString(text, ""), "")
	var targets []string
	for _, pattern := range []*regexp.Regexp{markdownLink, htmlLink} {
		for _, match := range pattern.FindAllStringSubmatch(text, -1) {
			if !siteLink.MatchString(match[1]) {
				targets = append(targets, match[1])
			}
		}
	}
	return targets
}

// brokenLink says what is wrong with a page's link, or nothing when it leads somewhere.
func brokenLink(test *testing.T, page, target string) string {
	path, heading, _ := strings.Cut(target, "#")
	file := page
	if path != "" {
		file = filepath.Join(filepath.Dir(page), path)
	}
	if _, err := os.Stat(file); err != nil {
		return "no such file"
	}
	if heading == "" || !strings.HasSuffix(file, ".md") {
		return ""
	}
	for _, match := range headingLine.FindAllStringSubmatch(codeBlock.ReplaceAllString(readText(test, file), ""), -1) {
		if headingAnchor(match[1]) == heading {
			return ""
		}
	}
	return "no such heading"
}

// headingAnchor is the #part GitHub gives a heading: lower case, spaces as dashes, and only
// letters, digits, dashes and underscores kept (an emoji goes, its space stays).
func headingAnchor(heading string) string {
	var anchor strings.Builder
	for _, character := range strings.ToLower(strings.ReplaceAll(heading, "`", "")) {
		switch {
		case character == ' ':
			anchor.WriteRune('-')
		case character == '-' || character == '_' || unicode.IsLetter(character) || unicode.IsDigit(character):
			anchor.WriteRune(character)
		}
	}
	return anchor.String()
}

// readText is a file's text.
func readText(test *testing.T, path string) string {
	test.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	return string(text)
}
