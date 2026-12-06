package frameloop

import (
	"testing"
	"time"
)

func TestABorrowedStepIsCountedAmongTheSteps(test *testing.T) {
	updates := 0
	clock := NewClock(0)
	if err := clock.BorrowStepOwingAtMost(countingApplication(&updates), 0); err != nil {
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
	if err := clock.BorrowStepOwingAtMost(app, 0); err != nil {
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
			if err := clock.BorrowStepOwingAtMost(app, 0); err != nil {
				test.Fatal(err)
			}
		}
	}
	elapsed := sizeChanges * betweenChanges.Seconds()
	if most := int(elapsed/step) + 1; updates > most {
		test.Fatalf("%v seconds of resizing ran %d steps, at most %d fit in that time", elapsed, updates, most)
	}
}

// A window dragged in split screen changes size on frame after frame, faster than steps come at
// 120 frames a second. Each such frame gets a step while less than a quarter of a second is owed,
// so none is painted at a size no step has seen; the program is then never further ahead of its
// clock than that, and once the drag ends that lead is forgiven, not paid back: two seconds are
// 120 steps and at most the quarter of a second borrowed.
func TestADragRunsAtMostAQuarterOfASecondAhead(test *testing.T) {
	const testRunningSeconds = 0.01
	updates := 0
	app := countingApplication(&updates)
	const step = 1.0 / 60
	clock := NewClock(step)
	const frame = time.Second / 120
	clock.previous = time.Now()
	stale := 0
	for index := range 240 {
		clock.previous = clock.previous.Add(-frame)
		resized := index < 120 // the first second is a drag
		stepped, err := StepFrame(clock, app, resized)
		if err != nil {
			test.Fatal(err)
		}
		if resized && !stepped && index < 30 { // a quarter of a second of borrowing at half a step a frame
			stale++
		}
		// the clock also counts the test's own running time, so the lead is measured with room for it
		if ahead := float64(updates)*step - float64(index+1)*frame.Seconds(); ahead > mostSecondsCaughtUp+step+testRunningSeconds {
			test.Fatalf("at frame %d the program is %.3f s ahead of its clock, more than %v and a step", index, ahead, mostSecondsCaughtUp)
		}
	}
	if stale > 0 {
		test.Errorf("%d of the drag's first 30 frames ran no step", stale)
	}
	if most := 121 + int(mostSecondsCaughtUp/step); updates < 119 || updates > most {
		test.Errorf("two seconds ran %d steps, want 120 and at most the drag's lead, %d in all", updates, most)
	}
}
