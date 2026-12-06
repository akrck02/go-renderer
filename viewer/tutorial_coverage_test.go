package viewer

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Hunter q, round 87: whether the tutorial's build test builds every snippet a newcomer copies.

// withoutIndentation is code with each line's leading space taken off, so a snippet is found in
// a program that indents it into main.
func withoutIndentation(code string) string {
	lines := strings.Split(code, "\n")
	for index, line := range lines {
		lines[index] = strings.TrimLeft(line, " \t")
	}
	return strings.Join(lines, "\n")
}

// Every Go snippet a lesson shows before its bonus, which a newcomer copies as they go, is in one
// of the programs the tutorial's build test builds, line by line (lesson 6's opening gets its
// call to findNode put inside it), so a wrong line there fails the build test.
func TestTheTutorialsBuildTestBuildsEverySnippetBeforeTheBonus(test *testing.T) {
	var built []string
	for _, program := range tutorialPrograms(test) {
		built = append(built, withoutIndentation(program))
	}
	lessons := []string{"1-meshes-and-nodes.md", "2-making-things-move.md", "3-light-sky-and-water.md",
		"4-labels-and-the-overlay.md", "5-editing-with-the-pointer.md", "6-scenes-from-files.md"}
	for _, lesson := range lessons {
		for index, block := range lessonBlocks(test, lesson) {
			if describesAType(block) {
				continue
			}
			for _, line := range strings.Split(withoutIndentation(block), "\n") {
				if line != "" && !inAny(built, line) {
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

// bonusBlocks gives a lesson's Go code blocks from its bonus on: the solutions a newcomer opens.
func bonusBlocks(test *testing.T, name string) []string {
	test.Helper()
	_, bonus, found := strings.Cut(readLesson(test, name), "## Bonus")
	if !found {
		return nil
	}
	var blocks []string
	for _, match := range regexp.MustCompile("(?s)```go\n(.*?)```").FindAllStringSubmatch(bonus, -1) {
		blocks = append(blocks, match[1])
	}
	return blocks
}

// The bonus solutions are copied too, and the build test stops at "## Bonus". Lesson 2's, pasted
// where it can run (in plantForest, before each tree is planted, where random is), does not
// build: its rotation is made and used nowhere, and the colour it appends is a second one per
// tree, as plant already appends white.
func TestLessonTwosBonusBuildsWhereItCanRun(test *testing.T) {
	if os.Getenv("GO_RENDERER_TUTORIAL_TESTS") == "" {
		test.Skip("set GO_RENDERER_TUTORIAL_TESTS=1 to build the tutorial's lessons (a cgo build of the viewer)")
	}
	test.Skip("hunter: lesson 2's bonus solution, which the build test never builds, does not compile where it can run (rotation declared and not used) and would give each tree two colours; bonus solutions are outside tutorialPrograms (severity 2, pre-existing; the build test misses it)")
	bonus := bonusBlocks(test, "2-making-things-move.md")
	if len(bonus) != 1 {
		test.Fatalf("lesson 2 has %d bonus blocks, want 1", len(bonus))
	}
	const plantCall = "\t\tplant(forest, x, height, z,"
	module := tutorialModule(test)
	path := filepath.Join(module, "lesson-2", "main.go")
	program, err := os.ReadFile(path)
	if err != nil {
		test.Fatal(err)
	}
	if !bytes.Contains(program, []byte(plantCall)) {
		test.Fatal("lesson 2's plantForest no longer plants with plant(forest, x, height, z, …): this test has nothing to check")
	}
	pasted := strings.Replace(string(program), plantCall, indented(indented(bonus[0]))+plantCall, 1)
	if err := os.WriteFile(path, []byte(pasted), 0o644); err != nil {
		test.Fatal(err)
	}
	goCommand(test, module, "vet", "./lesson-2")
}
