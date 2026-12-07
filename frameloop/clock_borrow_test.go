package frameloop

import (
	"testing"
	"time"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

func TestABorrowedStepIsCountedAmongTheSteps(test *testing.T) {
	updates := 0
	clock := stoppedClock(0)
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
	clock := stoppedClock(0.1)
	clock.previous = clock.now()
	if err := clock.BorrowStepOwingAtMost(app, 0); err != nil {
		test.Fatal(err)
	}
	clock.previous = clock.now().Add(-150 * time.Millisecond) // one and a half steps later
	if err := clock.Advance(app); err != nil {
		test.Fatal(err)
	}
	if updates != 1 || clock.Steps() != 1 {
		test.Fatalf("%d updates and %d steps, wanted only the borrowed one: half a step is still owed", updates, clock.Steps())
	}
	if wait := clock.UntilNextStep(); wait < 40*time.Millisecond || wait > 50*time.Millisecond {
		test.Fatalf("the next step is due in %v, want the 50ms left of the half step owed", wait)
	}
	clock.previous = clock.now().Add(-60 * time.Millisecond) // the owed half step, and a little more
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
	clock := stoppedClock(step)
	const sizeChanges = 30
	const betweenChanges = 4 * time.Millisecond // a size event at every refresh of a 240 Hz screen
	clock.previous = clock.now()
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
	updates := 0
	app := countingApplication(&updates)
	const step = 1.0 / 60
	clock := stoppedClock(step)
	const frame = time.Second / 120
	clock.previous = clock.now()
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
		if ahead := float64(updates)*step - float64(index+1)*frame.Seconds(); ahead > mostSecondsCaughtUp+step {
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

// aheadAfterFrames plays frames at 120 a second, each resized or not as resized says, and gives
// how far the program's steps ran ahead of the time that passed, in seconds.
func aheadAfterFrames(test *testing.T, frames int, resized func(frame int) bool) float64 {
	test.Helper()
	updates := 0
	app := countingApplication(&updates)
	const step = 1.0 / 60
	clock := stoppedClock(step)
	const frame = time.Second / 120
	clock.previous = clock.now()
	for index := range frames {
		clock.previous = clock.previous.Add(-frame)
		if _, err := StepFrame(clock, app, resized(index)); err != nil {
			test.Fatal(err)
		}
	}
	return float64(updates)*step - float64(frames)*frame.Seconds()
}

// A program never runs more than mostSecondsCaughtUp (and a step) ahead of its clock, however a
// window is dragged: a drag that pauses for a frame now and then, as a hand does and as size
// events that do not come every frame do, and one drag after another. Forgiving the debt at every
// unchanged frame lets the next frames borrow afresh, so a drag that pauses every fourth frame runs
// the program at one and a half times its pace for as long as it lasts, and each drag adds its
// quarter.
func TestAProgramStaysWithinAQuarterOfASecondOfItsClockThroughPausingDrags(test *testing.T) {
	most := mostSecondsCaughtUp + 1.0/60
	examples := map[string]func(frame int) bool{
		"a drag that pauses every fourth frame":            func(frame int) bool { return frame%4 != 3 },
		"four drags of half a second, half a second apart": func(frame int) bool { return frame%120 < 60 },
	}
	for name, resized := range examples {
		if ahead := aheadAfterFrames(test, 480, resized); ahead > most {
			test.Errorf("%s: the program ran %.2f s ahead of its clock, more than %.2f", name, ahead, most)
		}
	}
}

// longestStillAfterDrag plays a second of a window dragged at 120 frames a second, then frames at
// its last size, and gives the longest run of frames after the drag that ran no step: frames a
// continuous program does not paint, and a program on demand does not answer in.
func longestStillAfterDrag(test *testing.T, onDemand bool) int {
	test.Helper()
	updates := 0
	app := countingApplication(&updates)
	app.DrawOnDemand = onDemand
	clock := stoppedClock(1.0 / 60)
	const frame = time.Second / 120
	clock.previous = clock.now()
	still, longest := 0, 0
	for index := range 240 {
		clock.previous = clock.previous.Add(-frame)
		dragging := index < 120
		stepped, err := StepFrame(clock, app, dragging)
		if err != nil {
			test.Fatal(err)
		}
		if dragging {
			continue
		}
		if stepped {
			still = 0
			continue
		}
		still++
		longest = max(longest, still)
	}
	return longest
}

// Once a drag ends, the program goes on at its pace: at 120 frames a second, at most every other
// frame runs no step, as before the drag. Paying back the quarter of a second borrowed during the
// drag runs no step for about 30 frames instead: the picture stands still, and a program on demand
// does not answer a click, for a quarter of a second after every drag.
func TestAProgramDoesNotStandStillAfterADrag(test *testing.T) {
	for _, onDemand := range []bool{false, true} {
		if longest := longestStillAfterDrag(test, onDemand); longest > 2 {
			test.Errorf("on demand %v: %d frames in a row ran no step after the drag", onDemand, longest)
		}
	}
}

// size is a width and a height in pixels.
type size struct{ width, height int }

// staleFrames plays the drawing thread at a cap with a window that takes each of sizes on frame
// after frame from firstChange on, its surface one frame behind as Android's is, and gives the
// painted frames whose layout was made for another size.
func staleFrames(test *testing.T, framesPerSecond, firstChange int, sizes []size) []int {
	test.Helper()
	app := &window.Application{Input: input.NewState()}
	var laidOut size
	app.Update = func(app *window.Application, _ float64) error {
		laidOut = size{app.Input.FramebufferWidth, app.Input.FramebufferHeight}
		return nil
	}
	now := time.Unix(0, 0)
	clock := clockAt(&now)
	surface, window := sizes[0], sizes[0]
	var stale []int
	for frame := range 30 {
		now = now.Add(time.Second / time.Duration(framesPerSecond))
		if change := frame - firstChange; change >= 0 && change < len(sizes) {
			window = sizes[change]
		}
		before := size{app.Input.FramebufferWidth, app.Input.FramebufferHeight}
		app.Input.FramebufferWidth, app.Input.FramebufferHeight = surface.width, surface.height
		stepped, err := StepFrame(clock, app, surface != before)
		if err != nil {
			test.Fatal(err)
		}
		if !PaintWanted(app, frame == 0, surface != window, stepped) {
			continue
		}
		if laidOut != surface {
			stale = append(stale, frame)
		}
		surface = window // the surface takes the window's size once a frame is shown
	}
	return stale
}

// A frame is painted with a layout made for its size. Android's surface takes its window's new
// size only once a frame is shown, so a frame behind the window is painted whether a step ran or
// not. After a single rotation that frame still has the old size, the one the last Update saw. But
// when the window changes again before the surface caught up (a window dragged in split screen),
// the painted frame has the size of the first change, which no Update saw if no step was due: the
// frame borrows one, as on the desktop. So does the first frame, when it comes before a step is
// due: it was painted before any Update. At 120 frames a second every other frame runs no step, so
// the first change is played on a frame that steps and on one that does not.
func TestEveryFramePaintedAfterAResizeIsLaidOutForItsSize(test *testing.T) {
	turned := []size{{1080, 2400}, {2400, 1080}, {1200, 1080}, {1200, 2000}}
	dragged := []size{{1080, 2400}, {1100, 2300}, {1120, 2200}, {1140, 2100}, {1160, 2000}, {1180, 1900}, {1200, 1800}}
	for _, check := range []struct {
		name                         string
		framesPerSecond, firstChange int
		sizes                        []size
	}{
		{"turned, first change on a frame that steps", 120, 4, turned},
		{"turned, first change on a frame that does not", 120, 5, turned},
		{"dragged at a cap of 60", 60, 4, dragged},
		{"dragged at a cap of 120", 120, 4, dragged},
	} {
		if stale := staleFrames(test, check.framesPerSecond, check.firstChange, check.sizes); len(stale) > 0 {
			test.Errorf("%s: frames %v were painted with a layout for another size", check.name, stale)
		}
	}
}
