package frameloop

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

func countingApplication(updates *int) *window.Application {
	return &window.Application{Input: input.NewState(), Callbacks: window.Callbacks{
		Update: func(*window.Application, float64) error {
			*updates++
			return nil
		},
	}}
}

func TestStepOnceRunsExactlyOneStep(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	clock := NewClock(0)
	clock.previous = time.Now().Add(-time.Second) // a long sleep must not be caught up
	if err := clock.StepOnce(app); err != nil {
		test.Fatal(err)
	}
	if updates != 1 || clock.Steps() != 1 {
		test.Fatalf("updates %d, steps %d, want 1 and 1", updates, clock.Steps())
	}
}

func TestAdvanceCatchesUpAtMostAQuarterOfASecond(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	clock := NewClock(0.05)
	clock.previous = time.Now().Add(-10 * time.Second)
	if err := clock.Advance(app); err != nil {
		test.Fatal(err)
	}
	if updates != 5 {
		test.Fatalf("updates = %d, want 5 steps of 0.05 s in a quarter of a second", updates)
	}
}

func TestAStepClearsTheStepsInput(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	app.Input.Feed().MoveCursor(10, 10)
	app.Input.Feed().MoveCursor(20, 10)
	if err := RunUpdateStep(app, 0.1); err != nil {
		test.Fatal(err)
	}
	if app.Input.Feed().HasInput() {
		test.Fatal("the cursor's movement is still there after the step")
	}
}

func TestUntilNextStepIsNeverNegative(test *testing.T) {
	clock := NewClock(0.01)
	clock.previous = time.Now().Add(-time.Second)
	if wait := clock.UntilNextStep(); wait != 0 {
		test.Fatalf("wait = %v, want 0 for an overdue step", wait)
	}
}

// A frame of a program that draws on demand comes when input or the program asked for it, so it
// runs a step at once, borrowed from the next step's time. Frames that come faster than steps,
// as a fast screen's do for a program that asks for every next one, do not each get one: the next
// runs none while the borrowed step is owed, and asks for the frame again when a step is due.
func TestFramesOnDemandFasterThanStepsWaitForTheNextStep(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	app.DrawOnDemand = true
	clock := NewClock(1) // one step a second: none is due during the test
	if stepped, err := StepFrame(clock, app, false); err != nil || !stepped || updates != 1 {
		test.Fatalf("the first frame ran %d steps (stepped %v, %v), want one borrowed", updates, stepped, err)
	}
	if stepped, err := StepFrame(clock, app, false); err != nil || stepped || updates != 1 {
		test.Fatalf("a frame while the borrowed step is owed ran %d steps in all (stepped %v, %v), want still one", updates, stepped, err)
	}
	delay, wanted := app.Input.Feed().TakeFrameRequest()
	if !wanted || delay < 900*time.Millisecond {
		test.Errorf("the frame without a step asked for the next at %v (asked: %v), want when the next step is due, in about a second", delay, wanted)
	}
}
