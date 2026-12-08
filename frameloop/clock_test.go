package frameloop

import (
	"math"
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

// stoppedClock is NewClock with its time standing still: a test moves the time by moving the
// clock's previous instant back, and the time the test itself takes, a loaded machine's pauses
// included, counts for nothing.
func stoppedClock(step float64) *Clock {
	clock := NewClock(step)
	stopped := clock.previous
	clock.now = func() time.Time { return stopped }
	return clock
}

// clockAt is a Clock of steps of 1/60 of a second whose time is *at, which the test moves, so a
// loaded machine cannot make a step late.
func clockAt(at *time.Time) *Clock {
	clock := NewClock(1.0 / 60)
	clock.now = func() time.Time { return *at }
	clock.previous = *at
	return clock
}

func TestAdvanceCatchesUpAtMostAQuarterOfASecond(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	clock := stoppedClock(0.05)
	clock.previous = clock.now().Add(-10 * time.Second)
	if err := clock.advance(app); err != nil {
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

func TestTheTimeUntilTheNextStepIsNeverNegative(test *testing.T) {
	clock := stoppedClock(0.01)
	clock.previous = clock.now().Add(-time.Second)
	if wait := clock.untilNextStep(); wait != 0 {
		test.Fatalf("wait = %v, want 0 for an overdue step", wait)
	}
}

// A step that is not a number runs the program at 1/60 of a second, as 0 does: Update still runs.
// A step the program works out (0/0 for a rate it has not read yet) can be NaN.
func TestAStepThatIsNotANumberRunsAtTheDefaultStep(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	clock := stoppedClock(math.NaN())
	clock.previous = clock.now().Add(-time.Second)
	if err := clock.advance(app); err != nil {
		test.Fatal(err)
	}
	if clock.Step() != 1.0/60 || updates == 0 {
		test.Errorf("a NaN step is %v and a quarter of a second ran %d updates", clock.Step(), updates)
	}
}

// The pace tests run a Clock on a time they move; this one runs StepFrame on the real time, so a
// change that broke the pace on a phone still fails here. A resized first frame borrows a step; a
// frame 100 milliseconds later runs the 6 steps of 1/60 of a second that time holds, less the borrowed one (a loaded machine only makes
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

// runFrames runs a drawing thread's frames for a while of a clock's time the test moves, as a loop held to
// a cap does: a frame each interval, which runs its update steps. It returns the updates and the
// frames.
func runFrames(test *testing.T, framesPerSecond int, onDemand bool, length time.Duration) (updates, frames int) {
	test.Helper()
	app := &window.Application{Options: window.Options{DrawOnDemand: onDemand}}
	app.Update = func(*window.Application, float64) error { updates++; return nil }
	start := time.Unix(0, 0)
	now := start
	clock := clockAt(&now)
	interval := time.Second / time.Duration(framesPerSecond)
	for ; now.Sub(start) < length; now = now.Add(interval) {
		frames++
		if _, err := StepFrame(clock, app, false); err != nil {
			test.Fatal(err)
		}
	}
	return updates, frames
}

// A program that draws continuously runs as many update steps as the time requires, whatever the
// cap: at 30, 60 or 120 frames a second, half a second is 30 steps of 1/60 of a second, as on the
// desktop and in the browser. One step a frame ran 15 at a cap of 30, and 60 at a cap of 120.
func TestAContinuousProgramsPaceFollowsTheClockAtEveryCap(test *testing.T) {
	for _, framesPerSecond := range []int{30, 60, 120} {
		if updates, _ := runFrames(test, framesPerSecond, false, 500*time.Millisecond); updates < 29 || updates > 30 {
			test.Errorf("at a cap of %d: %d update steps in half a second, want 30", framesPerSecond, updates)
		}
	}
}

// A program that draws on demand and animates asks for every next frame, and its pace follows
// the clock too, as everywhere: half a second is 30 steps at 30 or 120 frames a second, and one
// more when its first frame borrowed one from the next step's time. One step a frame ran 15 and 60.
func TestAnAnimatingProgramOnDemandFollowsTheClockAtEveryCap(test *testing.T) {
	for _, framesPerSecond := range []int{30, 120} {
		if updates, _ := runFrames(test, framesPerSecond, true, 500*time.Millisecond); updates < 29 || updates > 31 {
			test.Errorf("at a cap of %d: %d update steps in half a second, want 30", framesPerSecond, updates)
		}
	}
}

// The clock runs every frame of every loop: stepping it, borrowing a step for a resized frame,
// looking at the program's request and asking how long to wait allocate nothing.
func TestAFrameOfTheClockAllocatesNothing(test *testing.T) {
	at := time.Now()
	clock := clockAt(&at)
	updates := 0
	app := countingApplication(&updates)
	app.DrawOnDemand = true
	frame := func() {
		at = at.Add(time.Second / 60)
		_, _ = StepFrame(clock, app, false)
		at = at.Add(time.Second / 240)
		_, _ = StepFrame(clock, app, true)
		app.Input.RequestFrame(time.Millisecond)
		NoteFrameRequest(clock, app)
		_ = clock.untilNextStep()
		_ = PaintWanted(app, true, false, true)
	}
	frame()
	if allocations := testing.AllocsPerRun(100, frame); allocations != 0 {
		test.Errorf("a frame of the clock allocated %v times", allocations)
	}
}
