package frameloop

import (
	"testing"
	"time"
)

// TestABorrowedStepIsTakenFromTheNextOnesTime wants the next step due in 40 to 50 ms: a window of
// 10 ms, which the machine's own time used to fill when the clock read time.Now. With the time
// stopped, a machine that stops the test between the two, for machinePause, changes nothing.
func TestTheWaitForAnOwedStepDoesNotDependOnTheMachinesPauses(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	clock := stoppedClock(0.1)
	clock.previous = clock.now()
	if err := clock.BorrowStepOwingAtMost(app, 0); err != nil {
		test.Fatal(err)
	}
	clock.previous = clock.now().Add(-150 * time.Millisecond) // one and a half steps later
	if err := clock.Advance(app); err != nil {
		test.Fatal(err)
	}
	time.Sleep(machinePause)
	if wait := clock.UntilNextStep(); wait < 40*time.Millisecond || wait > 50*time.Millisecond {
		test.Fatalf("after a pause of %v the next step is due in %v, want the 50ms left of the half step owed", machinePause, wait)
	}
}
