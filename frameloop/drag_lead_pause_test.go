package frameloop

import (
	"testing"
	"time"
)

// machinePause is how long a busy machine may stop the test once: a CI runner with two
// processors running WebAssembly tests twice (-count=2) beside others, or a garbage collection.
const machinePause = 20 * time.Millisecond

// TestADragRunsAtMostAQuarterOfASecondAhead simulates a drag's frames by moving the clock's
// previous time back a frame each turn, but the Clock reads time.Now itself, so the real time the
// test takes is counted too; the test allows 0.01 s for it. A machine that stops it a little
// longer once, as a loaded runner does, makes the program look further ahead than it is, and the
// test fails with nothing wrong: it failed so under WebAssembly here ("at frame 33 the program is
// 0.283 s ahead"), with the CI's jobs run side by side. The same drag, with one pause of the
// machine in it, keeps within the same lead: what the test measures is the simulated frames, not
// the machine's speed.
func TestADragsLeadDoesNotDependOnTheMachinesPauses(test *testing.T) {
	test.Skip("hunter: the drag test counts the machine's real time, so a loaded CI runner fails it (round 221)")
	const testRunningSeconds = 0.01 // the room the drag test gives the test's own running time
	updates := 0
	app := countingApplication(&updates)
	const step = 1.0 / 60
	clock := NewClock(step)
	const frame = time.Second / 120
	clock.previous = time.Now()
	for index := range 240 {
		clock.previous = clock.previous.Add(-frame)
		if index == 30 {
			time.Sleep(machinePause)
		}
		if _, err := StepFrame(clock, app, index < 120); err != nil {
			test.Fatal(err)
		}
		if ahead := float64(updates)*step - float64(index+1)*frame.Seconds(); ahead > mostSecondsCaughtUp+step+testRunningSeconds {
			test.Fatalf("at frame %d, after the machine paused %v, the program is %.3f s ahead of its simulated clock",
				index, machinePause, ahead)
		}
	}
}
