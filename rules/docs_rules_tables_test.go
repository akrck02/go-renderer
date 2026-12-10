package rules

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// contributingPage is the chapter for people who change the project: it names the guards behind
// each rule and the jobs the CI runs.
const contributingPage = "docs/8-contributing.md"

// workflowFile is the CI workflow whose jobs the contributing chapter's table describes.
const workflowFile = ".github/workflows/test.yaml"

// namedTestFile is a test file the chapter names between backquotes.
var namedTestFile = regexp.MustCompile("`([A-Za-z0-9_/]+_test\\.go)`")

// workflowJob is a job of the workflow: a key indented by two spaces under `jobs:`.
var workflowJob = regexp.MustCompile(`^  ([a-z0-9-]+):\s*$`)

// tableJob is a job the CI table names in the first cell of a row.
var tableJob = regexp.MustCompile("^\\| `([a-z0-9-]+)` \\|")

// The chapter tells a newcomer which test guards each rule, so they can read it and see what it
// asks. A guard renamed or removed would leave them looking for a file that is not there.
func TestEveryGuardTheContributingChapterNamesExists(test *testing.T) {
	page, err := os.ReadFile(contributingPage)
	if err != nil {
		test.Fatal(err)
	}
	for _, match := range namedTestFile.FindAllStringSubmatch(string(page), -1) {
		if _, err := os.Stat(match[1]); err != nil {
			test.Errorf("%s names %s, which is not in the repository", contributingPage, match[1])
		}
	}
}

// The CI table is how a contributor learns what a push must pass. A job added to the workflow and
// left out of the table runs unexplained, and a row for a job that is gone promises a check
// nobody makes.
func TestTheCITableNamesExactlyTheWorkflowJobs(test *testing.T) {
	page, err := os.ReadFile(contributingPage)
	if err != nil {
		test.Fatal(err)
	}
	workflow, err := os.ReadFile(workflowFile)
	if err != nil {
		test.Fatal(err)
	}
	documented := matchingLines(tableJob, sectionOf(string(page), "### What the CI checks", isPageHeading))
	run := matchingLines(workflowJob, sectionOf(string(workflow), "jobs:", isTopLevelKey))
	slices.Sort(documented)
	slices.Sort(run)
	if !slices.Equal(documented, run) {
		test.Errorf("the CI table names %v, but %s runs %v", documented, workflowFile, run)
	}
}

// sectionOf gives the lines after the line heading, up to the first line that ends the section.
func sectionOf(text, heading string, ends func(line string) bool) []string {
	lines := strings.Split(text, "\n")
	start := slices.Index(lines, heading)
	if start < 0 {
		return nil
	}
	section := lines[start+1:]
	if end := slices.IndexFunc(section, ends); end >= 0 {
		return section[:end]
	}
	return section
}

// isPageHeading tells whether a line of a Markdown page starts a heading, and so a new section.
func isPageHeading(line string) bool {
	return strings.HasPrefix(line, "#")
}

// isTopLevelKey tells whether a line of a YAML file starts a key of its own, unindented.
func isTopLevelKey(line string) bool {
	return line != "" && line[0] != ' ' && line[0] != '#'
}

// matchingLines gives the first group of each line the pattern matches.
func matchingLines(pattern *regexp.Regexp, lines []string) []string {
	var found []string
	for _, line := range lines {
		if match := pattern.FindStringSubmatch(line); match != nil {
			found = append(found, match[1])
		}
	}
	return found
}
