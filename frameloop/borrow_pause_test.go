package frameloop

import (
	"testing"
	"time"
)

// TestABorrowedStepIsTakenFromTheNextOnesTime sets the clock's last frame from time.Now and then
// reads how long until the next step against the real clock, wanting 40 to 50 ms: a window of
// 10 ms of the machine's own time. A machine that stops the test once between the two, for
// machinePause, fails it though the clock is right.
func TestTheWaitForAnOwedStepDoesNotDependOnTheMachinesPauses(test *testing.T) {
	test.Skip("hunter: the borrow test reads the wait against the real clock with 10 ms of room, so a loaded runner fails it (round 222)")
	updates := 0
	app := countingApplication(&updates)
	clock := NewClock(0.1)
	clock.previous = time.Now()
	if err := clock.BorrowStepOwingAtMost(app, 0); err != nil {
		test.Fatal(err)
	}
	clock.previous = time.Now().Add(-150 * time.Millisecond) // one and a half steps later
	if err := clock.Advance(app); err != nil {
		test.Fatal(err)
	}
	time.Sleep(machinePause)
	if wait := clock.UntilNextStep(); wait < 40*time.Millisecond || wait > 50*time.Millisecond {
		test.Fatalf("after a pause of %v the next step is due in %v, want the 50ms left of the half step owed", machinePause, wait)
	}
}
