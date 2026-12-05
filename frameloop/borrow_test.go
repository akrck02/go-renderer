package frameloop

import (
	"testing"
	"time"
)

func TestABorrowedStepIsCountedAmongTheSteps(test *testing.T) {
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
	if updates != 1 || clock.Steps() != 1 {
		test.Fatalf("%d updates and %d steps, wanted only the borrowed one: half a step is still owed", updates, clock.Steps())
	}
	if wait := clock.UntilNextStep(); wait < 40*time.Millisecond || wait > 50*time.Millisecond {
		test.Fatalf("the next step is due in %v, want the 50ms left of the half step owed", wait)
	}
	clock.previous = time.Now().Add(-60 * time.Millisecond) // the owed half step, and a little more
	if err := clock.Advance(app); err != nil {
		test.Fatal(err)
	}
	if updates != 2 || clock.Steps() != 2 {
		test.Fatalf("%d updates and %d steps once the debt was paid, want 2 and 2", updates, clock.Steps())
	}
}

// A window dragged to a new size changes size at every event, often faster than the steps come.
// Borrowing a whole step for each one runs the simulation faster than time passes, and the steps
// borrowed ahead are then owed: the world stands still after the drag for as long as it raced.
func TestResizingFasterThanTheStepsDoesNotRunAheadOfTime(test *testing.T) {
	test.Skip("hunter: BorrowStep borrows a whole step at every size change that finds none due, so a drag whose size events come faster than the steps (a 240 Hz screen, a 60 Hz step) runs the world four times too fast, then freezes it after the drag for three times as long (severity 2)")
	updates := 0
	app := countingApplication(&updates)
	const step = 1.0 / 60
	clock := NewClock(step)
	const sizeChanges = 30
	const betweenChanges = 4 * time.Millisecond // a size event at every refresh of a 240 Hz screen
	clock.previous = time.Now()
	for range sizeChanges {
		clock.previous = clock.previous.Add(-betweenChanges)
		before := clock.Steps()
		if err := clock.Advance(app); err != nil {
			test.Fatal(err)
		}
		if clock.Steps() == before { // what the window loop does for a frame at a new size
			if err := clock.BorrowStep(app); err != nil {
				test.Fatal(err)
			}
		}
	}
	elapsed := sizeChanges * betweenChanges.Seconds()
	if most := int(elapsed/step) + 1; updates > most {
		test.Fatalf("%v seconds of resizing ran %d steps, at most %d fit in that time", elapsed, updates, most)
	}
}
