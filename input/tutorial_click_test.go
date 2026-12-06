package input_test

import (
	"os"
	"strings"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 82: lesson 5 of the tutorial tells a click from the end of a drag.

// lessonFive is the tutorial's page whose clicked function this test plays input to.
const lessonFive = "../docs/3-the-quest/5-editing-with-the-pointer.md"

// tutorialClicked is the lesson's clicked, word for word; the test checks the page still says so.
func tutorialClicked(state *input.State) bool {
	return state.ButtonReleased(input.MouseLeft) && state.CursorDeltaX == 0 && state.CursorDeltaY == 0
}

// The lesson's checkpoint: "a drag still moves the map without planting". A person dragging the
// map stops the pointer before letting the button go, so the step of the release has no motion,
// and the lesson's clicked, which reads only that step, takes the drag for a click and plants a
// tree. Seen in the lesson's own program under Xvfb: a drag of 100 pixels, paused 0.2 s before
// the release, moved the map and planted a tree (217 to 218).
func TestTheTutorialsClickIsNotTheEndOfAPausedDrag(test *testing.T) {
	test.Skip("hunter: lesson 5's clicked takes a drag that pauses before the release for a click, so dragging the map plants a tree (severity 2, pre-existing)")
	page, err := os.ReadFile(lessonFive)
	if err != nil {
		test.Fatal(err)
	}
	if !strings.Contains(string(page), "return state.ButtonReleased(input.MouseLeft) && state.CursorDeltaX == 0 && state.CursorDeltaY == 0") {
		test.Fatal("the lesson's clicked changed: update tutorialClicked to match it")
	}
	state := input.NewState()
	feed := state.Feed()
	feed.MoveCursor(100, 100)
	feed.EndFrame()
	feed.SetButton(input.MouseLeft, true) // the press
	feed.EndFrame()
	feed.MoveCursor(150, 120) // the drag
	feed.EndFrame()
	feed.MoveCursor(200, 140)
	feed.EndFrame()
	feed.EndFrame()                        // the pause: the pointer rests
	feed.SetButton(input.MouseLeft, false) // the release
	if tutorialClicked(state) {
		test.Error("a drag of 100 pixels that paused before the release is a click to the lesson's clicked")
	}
}
