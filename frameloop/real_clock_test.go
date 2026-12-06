package frameloop

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

// Android's pace tests run on a fake clock that copies Clock; this one runs StepFrame on the real
// clock, so a change to either that broke the pace on a phone still fails here. A resized first frame borrows a step; a frame 100 milliseconds later runs the
// 6 steps of 1/60 of a second that time holds, less the borrowed one (a loaded machine only makes
// it later, and never more than the clock's quarter of a second).
func TestTheRealClockRunsAsManyStepsAsALateFrameHolds(test *testing.T) {
	updates := 0
	app := &window.Application{Input: input.NewState()}
	app.Update = func(*window.Application, float64) error { updates++; return nil }
	clock := NewClock(1.0 / 60)
	if _, err := StepFrame(clock, app, true); err != nil {
		test.Fatal(err)
	}
	if updates < 1 {
		test.Fatalf("a resized first frame ran %d steps, want a borrowed one", updates)
	}
	const late = 100 * time.Millisecond
	time.Sleep(late)
	before := updates
	if _, err := StepFrame(clock, app, false); err != nil {
		test.Fatal(err)
	}
	if steps := updates - before; steps < 5 || steps > 16 {
		test.Errorf("a frame %v late ran %d steps, want about 6 (at most 15, the quarter-second cap)", late, steps)
	}
}
