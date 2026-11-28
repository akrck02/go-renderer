package windowloop

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/input"
)

func TestTheScreenThatHoldsMostOfAWindowIsTheOneItFills(test *testing.T) {
	// a window from 1800 to 2400 across: 120 on a screen 0 to 1920 wide, 480 on the next
	if first, second := overlap(1800, 2400, 0, 1920), overlap(1800, 2400, 1920, 3840); first != 120 || second != 480 {
		test.Fatalf("the window shares %d with the first screen and %d with the second", first, second)
	}
	if apart := overlap(0, 100, 200, 300); apart != 0 {
		test.Fatalf("spans apart share %d", apart)
	}
}

// After going on or off the whole screen a window asks for frames until its size has arrived, so
// a window that draws on demand does not sleep on its old size; then it sleeps again.
func TestAWindowKeepsDrawingWhileItSettlesIntoTheWholeScreen(test *testing.T) {
	changed := time.Now()
	fullscreen := Fullscreen{on: true, settlesBy: changed.Add(settleTime)}
	state := input.NewState()
	fullscreen.KeepDrawing(state, changed.Add(settleTime/2))
	if _, wanted := state.Feed().TakeFrameRequest(); !wanted {
		test.Error("a window settling into the whole screen asked for no frame")
	}
	fullscreen.KeepDrawing(state, changed.Add(settleTime))
	if _, wanted := state.Feed().TakeFrameRequest(); wanted {
		test.Error("a window that has settled still asks for frames")
	}
	var never Fullscreen
	never.KeepDrawing(state, changed)
	if _, wanted := state.Feed().TakeFrameRequest(); wanted {
		test.Error("a window that never changed asks for frames")
	}
}
