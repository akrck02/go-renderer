package frameloop

import (
	"testing"
	"time"
)

func TestABorrowedStepIsCountedAmongTheSteps(test *testing.T) {
	test.Skip("hunter: BorrowStep runs an update but does not count it, so Steps is short of the steps run (severity 2)")
	updates := 0
	clock := NewClock(0)
	if err := clock.BorrowStep(countingApplication(&updates)); err != nil {
		test.Fatal(err)
	}
	if updates != 1 || clock.Steps() != 1 {
		test.Fatalf("updates %d, steps %d, want 1 and 1", updates, clock.Steps())
	}
}

func TestABorrowedStepIsTakenFromTheNextOnesTime(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	clock := NewClock(0.1)
	clock.previous = time.Now()
	if err := clock.BorrowStep(app); err != nil {
		test.Fatal(err)
	}
	clock.previous = time.Now().Add(-150 * time.Millisecond) // one and a half steps later
	if err := clock.Advance(app); err != nil {
		test.Fatal(err)
	}
	if updates != 1 {
		test.Fatalf("%d updates, wanted only the borrowed one: half a step is still owed", updates)
	}
}
