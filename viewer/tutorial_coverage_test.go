package viewer

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// withoutIndentation is code with each line's leading space taken off, so a snippet is found in
// a program that indents it into main.
func withoutIndentation(code string) string {
	lines := strings.Split(code, "\n")
	for index, line := range lines {
		lines[index] = strings.TrimLeft(line, " \t")
	}
	return strings.Join(lines, "\n")
}

// Every Go snippet a lesson shows, which a newcomer copies as they go, is in one of the programs
// the tutorial's build test builds, line by line (lesson 6's opening gets its call to findNode put
// inside it), so a wrong line there fails the build test. The bonus solutions and the final
// challenge's are too: the build test adds each to its lesson's program.
func TestTheTutorialsBuildTestBuildsEverySnippet(test *testing.T) {
	var built []string
	for _, program := range tutorialPrograms(test) {
		built = append(built, withoutIndentation(program))
	}
	lessons := []string{"1-meshes-and-nodes.md", "2-making-things-move.md", "3-light-sky-and-water.md",
		"4-labels-and-the-overlay.md", "5-editing-with-the-pointer.md", "6-scenes-from-files.md"}
	for _, lesson := range lessons {
		for index, block := range append(lessonBlocks(test, lesson), solutionBlocks(test, lesson)...) {
			if describesAType(block) {
				continue
			}
			for line := range strings.SplitSeq(withoutIndentation(block), "\n") {
				if line != "" && !updateMarker.MatchString(line+"\n") && !inAny(built, line) {
					test.Errorf("%s, block %d: %q is in no program the build test builds", lesson, index+1, line)
				}
			}
		}
	}
}

// inAny tells whether a line is in one of the programs.
func inAny(programs []string, line string) bool {
	for _, program := range programs {
		if strings.Contains(program, line) {
			return true
		}
	}
	return false
}

// The bonus solutions are copied too. Lesson 2's was a snippet with no place to run: pasted in
// plantForest, where random is, its rotation was made and used nowhere, and the colour it
// appended was a second one per tree, as plant already appends white. It is now a plant that
// replaces lesson 2's: the build test builds it, and it gives each tree one colour.
func TestLessonTwosBonusBuildsWhereItCanRun(test *testing.T) {
	bonus := tutorialPrograms(test)["lesson-2-bonus"]
	function := regexp.MustCompile(`(?ms)^func plant\(.*?^}\n`).FindString(bonus)
	if function == "" {
		test.Fatal("lesson 2's bonus program has no plant")
	}
	if colours := strings.Count(function, "forest.Colors = append("); colours != 1 {
		test.Errorf("lesson 2's bonus plant appends %d colours a tree, want 1", colours)
	}
	if !strings.Contains(function, "rotation,") {
		test.Error("lesson 2's bonus plant does not turn its tree by the rotation it makes")
	}
	if strings.Count(bonus, "\nfunc plant(") != 1 {
		test.Error("lesson 2's bonus plant is beside the lesson's own instead of in its place")
	}
}

// wholeProgramBlock is a fenced Go block, at any indent, with a "package main" line anywhere in it.
var wholeProgramBlock = regexp.MustCompile("(?sm)^[ \t]*```go[^\n]*\n(?:[^`]|`[^`]|``[^`])*?^[ \t]*package main\\b")

// Every Go block of the guides with a "package main" line is one of the programs the tutorial's
// build test builds: a program the scan cannot see would be left broken unseen. A whole program
// may start with its doc comment ("// Command clock draws …", as Go programs do), with a build
// constraint, or inside a list, indented.
func TestEveryWholeProgramOfTheGuidesIsBuilt(test *testing.T) {
	pages, err := filepath.Glob("../docs/4-guides/*.md")
	if err != nil {
		test.Fatal(err)
	}
	whole := 0
	for _, page := range pages {
		content, err := os.ReadFile(page)
		if err != nil {
			test.Fatal(err)
		}
		whole += len(wholeProgramBlock.FindAll(content, -1))
	}
	if built := len(guidePrograms(test)); built != whole {
		test.Errorf("the guides hold %d whole programs and the build test builds %d", whole, built)
	}
}
