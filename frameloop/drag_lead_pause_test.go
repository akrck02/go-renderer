package frameloop

import (
	"testing"
	"time"
)

// machinePause is how long a busy machine may stop the test once: a CI runner with two
// processors running WebAssembly tests twice (-count=2) beside others, or a garbage collection.
const machinePause = 20 * time.Millisecond

// TestADragRunsAtMostAQuarterOfASecondAhead simulates a drag's frames by moving the clock's
// previous time back a frame each turn. When the Clock read time.Now itself, the real time the
// test took was counted too, and a machine that stopped it a little once, as a loaded runner does,
// made the program look further ahead than it was: it failed so under WebAssembly ("at frame 33
// the program is 0.283 s ahead"). The same drag, with one pause of the machine in it, keeps within
// the same lead: what the test measures is the simulated frames, not the machine's speed.
func TestADragsLeadDoesNotDependOnTheMachinesPauses(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	const step = 1.0 / 60
	clock := stoppedClock(step)
	const frame = time.Second / 120
	clock.previous = clock.now()
	for index := range 240 {
		clock.previous = clock.previous.Add(-frame)
		if index == 30 {
			time.Sleep(machinePause)
		}
		if _, err := StepFrame(clock, app, index < 120); err != nil {
			test.Fatal(err)
		}
		if ahead := float64(updates)*step - float64(index+1)*frame.Seconds(); ahead > mostSecondsCaughtUp+step {
			test.Fatalf("at frame %d, after the machine paused %v, the program is %.3f s ahead of its simulated clock",
				index, machinePause, ahead)
		}
	}
}
