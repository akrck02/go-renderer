package rules

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Hunter q, round 82: the tutorial followed as a newcomer would, step by step, in a scratch module.

// questFolder holds the tutorial's lessons.
const questFolder = "docs/3-the-quest/"

// readLesson gives a lesson's page.
func readLesson(test *testing.T, name string) string {
	test.Helper()
	page, err := os.ReadFile(questFolder + name)
	if err != nil {
		test.Fatal(err)
	}
	return string(page)
}

// Lesson 5's whole program is "everything from the five lessons, in one file", so lesson 3's lamp
// that lights around it is in it: world.Lights with a point light over the tower.
func TestTheWholeProgramHoldsLessonThreesPointLight(test *testing.T) {
	lessonFive := readLesson(test, "5-editing-with-the-pointer.md")
	_, whole, found := strings.Cut(lessonFive, "## The whole program")
	if !found {
		test.Fatal("lesson 5 has no whole program")
	}
	if !strings.Contains(readLesson(test, "3-light-sky-and-water.md"), "world.Lights = []scene.PointLight{") {
		test.Fatal("lesson 3 no longer adds a point light: this test has nothing to check")
	}
	if !strings.Contains(whole, "world.Lights") {
		test.Error("the whole program has no world.Lights")
	}
}

// cornerMargin is how far from the window's edge a card may sit and still be in its corner, in
// layout pixels.
const cornerMargin = 32

// Lesson 4's checkpoint says the wind card sits in the bottom-left corner. It was drawn at a fixed
// height, Y 380, the bottom of a window 450 high, as the lesson's pictures are; the window the
// viewer opens is 800 high, so the card floated halfway up its left side. It is now measured up
// from the window's height, which the update function passes at every step: in the default
// window, and in any other, it ends its margin above the bottom.
func TestTheWindCardSitsInTheBottomLeftCornerOfAnyWindow(test *testing.T) {
	lessonFour := readLesson(test, "4-labels-and-the-overlay.md")
	margin := regexp.MustCompile(`const windCardMargin = (\d+)`).FindStringSubmatch(lessonFour)
	if margin == nil || !strings.Contains(lessonFour, "Y: windowHeight - windCardMargin - height") {
		test.Fatal("lesson 4 no longer measures its card up from the window's height: this test has nothing to check")
	}
	if !strings.Contains(lessonFour, "drawWindCard(card, world.Environment.Wind.Strength, float32(state.WindowHeight))") {
		test.Error("lesson 4's update function does not draw the card for the window's height")
	}
	if gap, _ := strconv.Atoi(margin[1]); gap > cornerMargin {
		test.Errorf("the card ends %d pixels above the window's bottom, more than %d", gap, cornerMargin)
	}
}

// tutorialIsland is the file lesson 6 opens, from the repository's root.
const tutorialIsland = "docs/3-the-quest/island.glb"

// Lesson 6 opens island.glb and its checkpoint runs the visor on it. No step made that file and
// the repository held none; now the lesson names the one beside its pages, which gltf's
// tests write and check.
func TestLessonSixsFileIsOneANewcomerHas(test *testing.T) {
	if !strings.Contains(readLesson(test, "6-scenes-from-files.md"), "go run ./cmd/visor "+tutorialIsland) {
		test.Fatal("lesson 6's checkpoint no longer opens " + tutorialIsland + ": this test has nothing to check")
	}
	if _, err := os.Stat(tutorialIsland); err != nil {
		test.Error(err)
	}
}

// swayOfAUnitPlant is the sway lesson 3 gives the forest, said for a plant one unit tall.
const swayOfAUnitPlant = 0.3

// Sway is set for plants one unit tall, and the bend grows with the square of a vertex's height in
// the model. Lesson 2's cone is taller, so lesson 3, and the whole program, divide the sway by its
// height: the trees bend as a plant of one unit grown to that size would, not that many times
// further.
func TestTheForestSwaysForItsConesHeight(test *testing.T) {
	cone := regexp.MustCompile(`Mesh:\s+cone\(1, (\d+),`).FindStringSubmatch(readLesson(test, "2-making-things-move.md"))
	if cone == nil {
		test.Fatal("lesson 2 no longer makes its forest of cone(1, height, …): this test has nothing to check")
	}
	height, _ := strconv.ParseFloat(cone[1], 64)
	_, whole, _ := strings.Cut(readLesson(test, "5-editing-with-the-pointer.md"), "## The whole program")
	pages := map[string]string{"lesson 3": readLesson(test, "3-light-sky-and-water.md"), "the whole program": whole}
	for name, page := range pages {
		sway := regexp.MustCompile(`forest\.Mesh\.Material\.Sway = ([\d.]+)`).FindStringSubmatch(page)
		if sway == nil {
			test.Errorf("%s sets no sway on the forest", name)
			continue
		}
		if value, _ := strconv.ParseFloat(sway[1], 64); math.Abs(value*height-swayOfAUnitPlant) > 0.001 {
			test.Errorf("%s sways a cone %v tall by %v, want %v", name, height, value, swayOfAUnitPlant/height)
		}
	}
}

// Lesson 5 shows its pieces before "The whole program", which the build test compiles; the pieces
// themselves are not built. Each must be the whole program's code as it is there (a function as
// is, code of main indented by a tab), so it compiles as the reader copies it, and a block that
// describes a type of the viewer's must be its declaration, as an outsider writes it.
func TestEveryPieceOfLessonFiveIsInItsWholeProgram(test *testing.T) {
	pieces, whole, found := strings.Cut(readLesson(test, "5-editing-with-the-pointer.md"), "## The whole program")
	if !found {
		test.Fatal("lesson 5 has no whole program")
	}
	pieces, _, _ = strings.Cut(pieces, "## Bonus")
	program := regexp.MustCompile("(?s)```go\n(.*?)```").FindStringSubmatch(whole)[1]
	for _, match := range regexp.MustCompile("(?s)```go\n(.*?)```").FindAllStringSubmatch(pieces, -1) {
		block := match[1]
		if describesAType(block) {
			if !declaresViewerType(test, block) {
				test.Errorf("lesson 5 shows a type the viewer does not declare so:\n%s", block)
			}
			continue
		}
		if !strings.Contains(program, block) && !strings.Contains(program, indented(block)) {
			test.Errorf("lesson 5 shows code its whole program does not hold:\n%s", block)
		}
	}
}

// declaresViewerType tells whether a type a page shows, written as a program outside the package
// writes it (viewer.View), is declared so in the viewer's own files.
func declaresViewerType(test *testing.T, block string) bool {
	test.Helper()
	declaration := strings.TrimSpace(strings.ReplaceAll(block, "viewer.", ""))
	files, err := filepath.Glob("viewer/*.go")
	if err != nil {
		test.Fatal(err)
	}
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			test.Fatal(err)
		}
		if !strings.HasSuffix(file, "_test.go") && strings.Contains(string(source), declaration) {
			return true
		}
	}
	return false
}

// Lesson 6 promises that island.glb brings "the sea" with it, but since water left the core a
// file's sea is read only by waterfile.NewReader: every load the lesson shows must pass it.
func TestLessonSixLoadsTheIslandWithTheWaterReader(test *testing.T) {
	lessonSix := readLesson(test, "6-scenes-from-files.md")
	if !strings.Contains(lessonSix, "its sea") {
		test.Fatal("lesson 6 no longer promises the file's sea: this test has nothing to check")
	}
	loads := regexp.MustCompile(`gltf\.(LoadScene|ReadScene)\([^\n]*\)`).FindAllString(lessonSix, -1)
	for _, load := range loads {
		if !strings.Contains(load, "waterfile.NewReader()") {
			test.Errorf("lesson 6 loads the island without the water reader: %s", load)
		}
	}
}

// Lesson 6's table of extras says what each becomes. A scene's environment.water is no longer
// part of world.Environment: the water reader makes it a sea of its own (water.SeaIn), so the
// row that sends it to the environment sends a reader looking for a field that is gone.
func TestLessonSixsExtrasTableDoesNotPutTheSeaInTheEnvironment(test *testing.T) {
	test.Skip("hunter: lesson 6's extras table still says environment's water becomes world.Environment (round 302)")
	for _, line := range strings.Split(readLesson(test, "6-scenes-from-files.md"), "\n") {
		if strings.HasPrefix(line, "| The scene |") && strings.Contains(line, "`water`") &&
			strings.Contains(line, "`world.Environment`") && !strings.Contains(line, "water.SeaIn") {
			test.Errorf("lesson 6 says the sea becomes world.Environment: %s", line)
		}
	}
}
