package viewer

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Hunter q, round 82: the tutorial followed as a newcomer would, step by step, in a scratch module.

// questFolder holds the tutorial's lessons.
const questFolder = "../docs/3-the-quest/"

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
	test.Skip("hunter: lesson 5's whole program, \"everything from the five lessons\", leaves out lesson 3's point light (world.Lights) (severity 1, pre-existing)")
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
// layout pixels: the card's own gap from the left edge is 16.
const cornerMargin = 32

// Lesson 4's checkpoint says the wind card sits in the bottom-left corner. It is drawn at a fixed
// height, Y 380 and 52 high, which is the bottom of a window 450 high, as the lesson's pictures
// are; the window the viewer opens is 800 high, so the card floats halfway up its left side.
func TestTheWindCardSitsInTheBottomLeftCornerOfTheDefaultWindow(test *testing.T) {
	test.Skip("hunter: lesson 4's wind card is drawn at Y 380, halfway up the viewer's 800-pixel window, not in its bottom-left corner as the checkpoint says (severity 2, pre-existing)")
	card := regexp.MustCompile(`card := draw2d.Rectangle\{X: (\d+), Y: (\d+), Width: \d+, Height: (\d+)\}`).
		FindStringSubmatch(readLesson(test, "4-labels-and-the-overlay.md"))
	if card == nil {
		test.Fatal("lesson 4 no longer draws its card with a fixed rectangle: this test has nothing to check")
	}
	top, _ := strconv.Atoi(card[2])
	height, _ := strconv.Atoi(card[3])
	if bottom, window := top+height, DefaultOptions().Height; window-bottom > cornerMargin {
		test.Errorf("the card ends %d pixels down a window %d high, %d above its bottom", bottom, window, window-bottom)
	}
}

// Lesson 6 opens island.glb and its checkpoint runs the visor on it, but no step makes that file
// and the repository holds none: a newcomer cannot follow the lesson as written.
func TestLessonSixsFileIsOneANewcomerHas(test *testing.T) {
	test.Skip("hunter: lesson 6 and its checkpoint open island.glb, which no step makes and the repository does not hold (severity 1, pre-existing)")
	if !strings.Contains(readLesson(test, "6-scenes-from-files.md"), `go run ./cmd/visor island.glb`) {
		test.Fatal("lesson 6's checkpoint no longer opens island.glb: this test has nothing to check")
	}
	found := false
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Name() == "island.glb" {
			found = true
		}
		return err
	})
	if err != nil {
		test.Fatal(err)
	}
	if !found {
		test.Error("the repository has no island.glb for lesson 6 to open")
	}
}
