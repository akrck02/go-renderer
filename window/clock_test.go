package window

import (
	"math"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/input"
)

func countingApplication(updates *int) *Application {
	return &Application{Input: input.NewState(), Callbacks: Callbacks{
		Update: func(*Application, float64) error {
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

// The pace tests run a Clock on a time they move; this one runs stepFrame on the real time, so a
// change that broke the pace on a phone still fails here. A resized first frame borrows a step; a
// frame 100 milliseconds later runs the 6 steps of 1/60 of a second that time holds, less the borrowed one (a loaded machine only makes
// it later, and never more than the clock's quarter of a second).
func TestTheRealClockRunsAsManyStepsAsALateFrameHolds(test *testing.T) {
	updates := 0
	app := &Application{Input: input.NewState()}
	app.Update = func(*Application, float64) error { updates++; return nil }
	clock := NewClock(1.0 / 60)
	if _, err := clock.stepFrame(app, true); err != nil {
		test.Fatal(err)
	}
	if updates < 1 {
		test.Fatalf("a resized first frame ran %d steps, want a borrowed one", updates)
	}
	const late = 100 * time.Millisecond
	time.Sleep(late)
	before := updates
	if _, err := clock.stepFrame(app, false); err != nil {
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
	app := &Application{Options: Options{DrawOnDemand: onDemand}}
	app.Update = func(*Application, float64) error { updates++; return nil }
	start := time.Unix(0, 0)
	now := start
	clock := clockAt(&now)
	interval := time.Second / time.Duration(framesPerSecond)
	for ; now.Sub(start) < length; now = now.Add(interval) {
		frames++
		if _, err := clock.stepFrame(app, false); err != nil {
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
		_, _ = clock.stepFrame(app, false)
		at = at.Add(time.Second / 240)
		_, _ = clock.stepFrame(app, true)
		app.Input.RequestFrame(time.Millisecond)
		clock.noteFrameRequest(app)
		_ = clock.untilNextStep()
		_ = paintWanted(app, Surface{Fresh: true}, true)
	}
	frame()
	allocations := testing.AllocsPerRun(3, func() { // three runs of many frames: an allocation every few frames shows in each, a stray one in the runtime is averaged away
		for range 100 {
			frame()
		}
	})
	if allocations != 0 {
		test.Errorf("a hundred frames of the clock allocated %v times", allocations)
	}
}

func TestABorrowedStepIsCountedAmongTheSteps(test *testing.T) {
	updates := 0
	clock := stoppedClock(0)
	if err := clock.borrowStepOwingAtMost(countingApplication(&updates), 0); err != nil {
		test.Fatal(err)
	}
	if updates != 1 || clock.steps != 1 {
		test.Fatalf("updates %d, steps %d, want 1 and 1", updates, clock.steps)
	}
}

func TestABorrowedStepIsTakenFromTheNextOnesTime(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	clock := stoppedClock(0.1)
	clock.previous = clock.now()
	if err := clock.borrowStepOwingAtMost(app, 0); err != nil {
		test.Fatal(err)
	}
	clock.previous = clock.now().Add(-150 * time.Millisecond) // one and a half steps later
	if err := clock.advance(app); err != nil {
		test.Fatal(err)
	}
	if updates != 1 || clock.steps != 1 {
		test.Fatalf("%d updates and %d steps, wanted only the borrowed one: half a step is still owed", updates, clock.steps)
	}
	if wait := clock.untilNextStep(); wait < 40*time.Millisecond || wait > 50*time.Millisecond {
		test.Fatalf("the next step is due in %v, want the 50ms left of the half step owed", wait)
	}
	clock.previous = clock.now().Add(-60 * time.Millisecond) // the owed half step, and a little more
	if err := clock.advance(app); err != nil {
		test.Fatal(err)
	}
	if updates != 2 || clock.steps != 2 {
		test.Fatalf("%d updates and %d steps once the debt was paid, want 2 and 2", updates, clock.steps)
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
		before := clock.steps
		if err := clock.advance(app); err != nil {
			test.Fatal(err)
		}
		if clock.steps == before { // what the window loop does for a frame at a new size
			if err := clock.borrowStepOwingAtMost(app, 0); err != nil {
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
		stepped, err := clock.stepFrame(app, resized)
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
		if _, err := clock.stepFrame(app, resized(index)); err != nil {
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
		stepped, err := clock.stepFrame(app, dragging)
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
	app := &Application{Input: input.NewState()}
	var laidOut size
	app.Update = func(app *Application, _ float64) error {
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
		stepped, err := clock.stepFrame(app, surface != before)
		if err != nil {
			test.Fatal(err)
		}
		if !paintWanted(app, Surface{Fresh: frame == 0, Behind: surface != window}, stepped) {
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

// framesTwentyASecond is the time between frames of a slow device, 20 frames a second.
const framesTwentyASecond = 50 * time.Millisecond

// onDemandFrame runs one frame of a program on demand the way the backends do (window/desktop,
// browser, android): the steps (stepFrame), then the drawing, a look at what it asked for
// (noteFrameRequest), then the loop takes the program's frame request. waited is the time since the last frame, without sleeping through it. It returns
// whether the program asked for another frame.
func onDemandFrame(test *testing.T, clock *Clock, app *Application, waited time.Duration) bool {
	test.Helper()
	clock.previous = clock.previous.Add(-waited)
	if _, err := clock.stepFrame(app, false); err != nil {
		test.Fatal(err)
	}
	if app.Draw != nil {
		if err := app.Draw(app); err != nil {
			test.Fatal(err)
		}
		clock.noteFrameRequest(app)
	}
	_, asked := app.Input.Feed().TakeFrameRequest()
	return asked
}

// onDemandApplication is a program on demand that counts its update steps. Its input's clock
// stands still, as the frame clock of stoppedClock does: what a request is judged by is what the
// test asks, never the real time the test happens to take between asking and judging.
func onDemandApplication(updates *int) *Application {
	app := countingApplication(updates)
	app.DrawOnDemand = true
	stopped := time.Unix(0, 0)
	app.Input.Now = func() time.Time { return stopped }
	return app
}

// An animation on demand that asks for its next frame while drawing (Draw may, as Update may:
// both have the application's input) keeps the clock's pace, as one asking from Update does: at
// 20 frames a second, three steps a frame.
func TestAnAnimationAskingForFramesFromDrawKeepsTheClocksPace(test *testing.T) {
	const frames = 20
	updates := 0
	app := onDemandApplication(&updates)
	app.Draw = func(app *Application) error {
		app.Input.RequestFrame(0) // the lamp never stops
		return nil
	}
	clock := stoppedClock(1.0 / 60)
	onDemandFrame(test, clock, app, 0)
	updates = 0
	for range frames {
		onDemandFrame(test, clock, app, framesTwentyASecond)
	}
	if wanted := 3 * frames; updates < wanted-3 {
		test.Errorf("%d frames of %v ran %d steps, want about %d", frames, framesTwentyASecond, updates, wanted)
	}
}

// A program on demand that asks for one frame (something settles into place on the next) is owed
// the time until it; once it stops asking, the press after an idle runs one step.
func TestAProgramThatAsksOnceIsOwedThatFrameAndThenWaits(test *testing.T) {
	updates := 0
	asking := true
	app := onDemandApplication(&updates)
	app.Update = func(app *Application, _ float64) error {
		updates++
		if asking {
			app.Input.RequestFrame(0)
			asking = false
		}
		return nil
	}
	clock := stoppedClock(1.0 / 60)
	if !onDemandFrame(test, clock, app, 0) {
		test.Fatal("the program's request was lost")
	}
	updates = 0
	onDemandFrame(test, clock, app, 100*time.Millisecond)
	if updates < 5 {
		test.Errorf("the frame asked for 100 ms later ran %d steps, want the 5 or 6 its time holds", updates)
	}
	updates = 0
	onDemandFrame(test, clock, app, idle)
	if updates != 1 {
		test.Errorf("the press after %v idle ran %d steps, want 1", idle, updates)
	}
}

// longUpdate is an update step that takes long (a level loaded, a large layout).
const longUpdate = 100 * time.Millisecond

// Input that arrives while a long update step runs, in a program that asked for no frame, is
// answered by one step: the time the step took was not time anything moved.
func TestInputDuringALongUpdateIsAnsweredByOneStep(test *testing.T) {
	updates := 0
	app := onDemandApplication(&updates)
	slow := true
	clock := stoppedClock(1.0 / 60)
	app.Update = func(*Application, float64) error {
		updates++
		if slow {
			clock.previous = clock.previous.Add(-longUpdate) // the step's time passes, without sleeping through it
			slow = false
		}
		return nil
	}
	onDemandFrame(test, clock, app, idle) // the press that starts the long step
	updates = 0
	onDemandFrame(test, clock, app, 0) // the press that came during it
	if updates != 1 {
		test.Errorf("input during a %v step was answered by %d steps, want 1", longUpdate, updates)
	}
}

// An animation that ends (a panel that slid open) stops asking for frames: the press after the
// next idle runs one step, not the wait's.
func TestAfterAnAnimationEndsAnIdleIsNotOwed(test *testing.T) {
	const animationSteps = 10
	updates := 0
	app := onDemandApplication(&updates)
	app.Update = func(app *Application, _ float64) error {
		updates++
		if updates < animationSteps {
			app.Input.RequestFrame(0)
		}
		return nil
	}
	clock := stoppedClock(1.0 / 60)
	for frame := 0; onDemandFrame(test, clock, app, 20*time.Millisecond); frame++ {
		if frame > 4*animationSteps {
			test.Fatal("the animation never stopped asking")
		}
	}
	before := updates
	onDemandFrame(test, clock, app, idle)
	if ran := updates - before; ran != 1 {
		test.Errorf("the press %v after the animation ended ran %d steps, want 1", idle, ran)
	}
}

// caretBlink is how long a caret stays on, or off.
const caretBlink = 500 * time.Millisecond

// A program on demand that asks for a frame later, with nothing moving until then (a caret's
// blink, a tooltip due: RequestFrame's own examples), is not owed the wait: the frame that blinks
// runs one step, as the press after an idle does, not a quarter of a second's.
func TestAFrameAskedForLaterIsNotOwedTheWait(test *testing.T) {
	updates := 0
	app := onDemandApplication(&updates)
	app.Update = func(app *Application, _ float64) error {
		updates++
		app.Input.RequestFrame(caretBlink)
		return nil
	}
	clock := stoppedClock(1.0 / 60)
	onDemandFrame(test, clock, app, 0)
	updates = 0
	onDemandFrame(test, clock, app, caretBlink)
	if updates != 1 {
		test.Errorf("the blink %v later ran %d steps, want 1", caretBlink, updates)
	}
}

// A wait asked for again and again (a caret blinks every half second as long as its field has
// the focus) is still a wait: every blink runs one step. Repeating cannot tell a slow animation
// from it, so the window's docs send slow animations to ask sooner instead.
func TestAWaitAskedForAgainAndAgainRunsOneStepEachTime(test *testing.T) {
	const blinks = 5
	updates := 0
	app := onDemandApplication(&updates)
	app.Update = func(app *Application, _ float64) error {
		updates++
		app.Input.RequestFrame(caretBlink)
		return nil
	}
	clock := stoppedClock(1.0 / 60)
	onDemandFrame(test, clock, app, 0)
	for blink := range blinks {
		updates = 0
		onDemandFrame(test, clock, app, caretBlink)
		if updates != 1 {
			test.Errorf("blink %d ran %d steps, want 1", blink, updates)
		}
	}
}

// idle is a wait for input long enough that, owed, it would run the most steps a frame catches up.
const idle = 400 * time.Millisecond

// A program that draws on demand and asked for no frame has nothing moving while it waits: the
// frame that answers the next press runs one step, where owing the wait ran a quarter of a
// second's (14 at 60 a second), and an interface built in each step was built 14 times for it.
func TestTheFirstFrameAfterAnIdleOnDemandRunsOneStep(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	app.DrawOnDemand = true
	clock := stoppedClock(1.0 / 60)
	if _, err := clock.stepFrame(app, false); err != nil {
		test.Fatal(err)
	}
	clock.previous = clock.previous.Add(-idle) // the wait, without sleeping through it
	updates = 0
	if _, err := clock.stepFrame(app, false); err != nil {
		test.Fatal(err)
	}
	if updates != 1 {
		test.Errorf("the frame after %v idle ran %d steps, want 1", idle, updates)
	}
}

// A program on demand that asked for its next frame is moving: the time until that frame is
// owed to it, as to a continuous program, so it keeps the clock's pace.
func TestAFrameOnDemandThatWasAskedForIsOwedTheTimeThatPassed(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	app.DrawOnDemand = true
	app.Update = func(*Application, float64) error {
		updates++
		app.Input.RequestFrame(0) // something eases into place
		return nil
	}
	clock := stoppedClock(1.0 / 60)
	if _, err := clock.stepFrame(app, false); err != nil {
		test.Fatal(err)
	}
	clock.previous = clock.previous.Add(-100 * time.Millisecond)
	updates = 0
	if _, err := clock.stepFrame(app, false); err != nil {
		test.Fatal(err)
	}
	if updates < 5 {
		test.Errorf("the frame asked for 100 ms later ran %d steps, want the 5 or 6 its time holds", updates)
	}
}

// askingApplication is a program on demand that counts its steps and asks for its next frame
// from Update and from Draw, each after its own delay when it has one.
func askingApplication(updates *int, fromUpdate, fromDraw *time.Duration) *Application {
	app := onDemandApplication(updates)
	app.Update = func(app *Application, _ float64) error {
		*updates++
		if *fromUpdate >= 0 {
			app.Input.RequestFrame(*fromUpdate)
		}
		return nil
	}
	app.Draw = func(app *Application) error {
		if *fromDraw >= 0 {
			app.Input.RequestFrame(*fromDraw)
		}
		return nil
	}
	return app
}

// noRequest marks a callback that asks for no frame.
const noRequest = time.Duration(-1)

// An animation that slows down asks for frames ever further apart: one asked for just under
// shortestWait ahead is owed its time, as every frame of an animation is, and one exactly
// shortestWait ahead, or just over, is a wait, answered with one step, as the frame rule says
// (Options.DrawOnDemand).
func TestAFrameAskedForJustUnderAWaitIsOwedItsTimeAndOneAtTheWaitIsNot(test *testing.T) {
	for _, check := range []struct {
		delay time.Duration
		least int
		most  int
	}{
		{shortestWait - time.Millisecond, 4, 6}, // one of its six steps borrowed by the frame before
		{shortestWait, 1, 1},
		{shortestWait + time.Millisecond, 1, 1},
	} {
		updates := 0
		fromUpdate, fromDraw := check.delay, noRequest
		app := askingApplication(&updates, &fromUpdate, &fromDraw)
		clock := stoppedClock(1.0 / 60)
		onDemandFrame(test, clock, app, 0)
		updates = 0
		onDemandFrame(test, clock, app, check.delay)
		if updates < check.least || updates > check.most {
			test.Errorf("a frame asked for %v ahead ran %d steps, want %d to %d", check.delay, updates, check.least, check.most)
		}
	}
}

// stepTakes is how long the test below lets a frame's step take on input's clock: a few
// milliseconds, what a slow Update, a collection or a busy browser tab costs.
const stepTakes = 2 * time.Millisecond

// A frame asked for just over shortestWait ahead is a wait, however long the step that asked for
// it took: the program asked for a wait, and the frame rule (Options.DrawOnDemand) judges
// what it asked. Here input's clock moves on stepTakes each time it is read, as a real clock does
// while a step runs, and the frame clock stands still. Judged by the time left, a request read a
// few milliseconds later fell under shortestWait, and the frame ran 5 steps: the wasm run in CI
// once took that long.
func TestAFrameAskedForJustOverAWaitIsAWaitHoweverLongItsStepTook(test *testing.T) {
	updates := 0
	fromUpdate, fromDraw := shortestWait+time.Millisecond, noRequest
	app := askingApplication(&updates, &fromUpdate, &fromDraw)
	inputTime := time.Unix(0, 0)
	app.Input.Now = func() time.Time {
		inputTime = inputTime.Add(stepTakes)
		return inputTime
	}
	clock := stoppedClock(1.0 / 60)
	onDemandFrame(test, clock, app, 0)
	updates = 0
	onDemandFrame(test, clock, app, fromUpdate)
	if updates != 1 {
		test.Errorf("a frame asked for %v ahead, by a step of %v, ran %d steps, want 1", fromUpdate, stepTakes, updates)
	}
}

// An animation that asks for its next frame from Draw is owed its time even when Update asked for
// a wait first that comes due a moment sooner: here Update asks for a blink 101 ms ahead, and Draw,
// 3 ms later, for the animation's next frame 99 ms ahead. The blink's instant is the earlier, but
// the delay asked is the shortest of the two (Feed.AskedFrameDelay): the frame is an animation's,
// and runs the steps its time owes, not one.
func TestAnAnimationAskedFromDrawJustAfterAWaitFromUpdateIsOwedItsTime(test *testing.T) {
	updates := 0
	fromUpdate, fromDraw := shortestWait+time.Millisecond, shortestWait-time.Millisecond
	app := askingApplication(&updates, &fromUpdate, &fromDraw)
	inputTime := time.Unix(1000, 0)
	app.Input.Now = func() time.Time { return inputTime }
	draw := app.Draw
	app.Draw = func(app *Application) error {
		inputTime = inputTime.Add(3 * time.Millisecond) // Update's step ran on before the frame was drawn
		return draw(app)
	}
	clock := stoppedClock(1.0 / 60)
	onDemandFrame(test, clock, app, 0)
	updates = 0
	onDemandFrame(test, clock, app, fromUpdate)
	if updates < 4 {
		test.Errorf("a frame an animation asked for %v ahead ran %d steps, want the 4 to 6 of its time", fromDraw, updates)
	}
}

// A program that asks for a frame from Update and from Draw (a caret's blink from one, an
// animation from the other) is owed the time of the nearer request, whichever callback made it.
func TestRequestsFromUpdateAndDrawCountByTheNearer(test *testing.T) {
	for _, check := range []struct {
		name                 string
		fromUpdate, fromDraw time.Duration
	}{
		{"a blink from Update, an animation from Draw", 500 * time.Millisecond, 0},
		{"an animation from Update, a blink from Draw", 0, 500 * time.Millisecond},
	} {
		updates := 0
		fromUpdate, fromDraw := check.fromUpdate, check.fromDraw
		app := askingApplication(&updates, &fromUpdate, &fromDraw)
		clock := stoppedClock(1.0 / 60)
		onDemandFrame(test, clock, app, 0)
		updates = 0
		onDemandFrame(test, clock, app, framesTwentyASecond)
		if updates < 2 {
			test.Errorf("%s: the next frame, %v later, ran %d steps, want the 3 its time holds", check.name, framesTwentyASecond, updates)
		}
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
	clock := stoppedClock(1) // one step a second: none is due during the test
	if stepped, err := clock.stepFrame(app, false); err != nil || !stepped || updates != 1 {
		test.Fatalf("the first frame ran %d steps (stepped %v, %v), want one borrowed", updates, stepped, err)
	}
	if stepped, err := clock.stepFrame(app, false); err != nil || stepped || updates != 1 {
		test.Fatalf("a frame while the borrowed step is owed ran %d steps in all (stepped %v, %v), want still one", updates, stepped, err)
	}
	delay, wanted := app.Input.Feed().TakeFrameRequest()
	if !wanted || delay < 900*time.Millisecond {
		test.Errorf("the frame without a step asked for the next at %v (asked: %v), want when the next step is due, in about a second", delay, wanted)
	}
}

// A display's frames come a step apart on average but not exactly: the loop wakes a little early
// or late after each vsync, and the next frame makes up for it. When the time left over from the
// last step sits close to a step's edge, as it does for about one start in ten with a jitter of a
// millisecond, a frame that came 0.5 ms early runs no step and is not painted, and the next runs
// two: half the frames shown, and the motion judders for as long as the program runs. A frame
// within the jitter of one step counts as exactly one step, so each frame runs one.
func TestAFrameAStepApartWithVsyncJitterRunsOneStep(test *testing.T) {
	const step, jitter = time.Second / 60, 500 * time.Microsecond // clockAt's step
	at := time.Unix(1000, 0)
	clock := clockAt(&at)
	clock.accumulated = 0.0001 // left over from the steps so far, just past a step's edge
	updates := 0
	app := countingApplication(&updates)
	offOneStep := 0
	for frame := range 120 {
		elapsed := step - jitter
		if frame%2 == 1 {
			elapsed += 2 * jitter
		}
		at = at.Add(elapsed)
		before := updates
		if _, err := clock.stepFrame(app, false); err != nil {
			test.Fatal(err)
		}
		if updates-before != 1 {
			offOneStep++
		}
	}
	if offOneStep > 2 {
		test.Errorf("%d of 120 frames a step apart, give or take %v, ran no step or two", offOneStep, jitter)
	}
}

// Snapping a frame to one step must not change the program's pace: a display whose frames come
// a little slower or a little faster than the steps, always within the jitter, still runs the
// steps its time holds, not one a frame.
func TestFramesSnappedToAStepStillKeepTheClocksPace(test *testing.T) {
	const step, frames = time.Second / 60, 600 // clockAt's step
	for _, off := range []time.Duration{300 * time.Microsecond, -300 * time.Microsecond} {
		at := time.Unix(1000, 0)
		clock := clockAt(&at)
		updates := 0
		app := countingApplication(&updates)
		for range frames {
			at = at.Add(step + off)
			if _, err := clock.stepFrame(app, false); err != nil {
				test.Fatal(err)
			}
		}
		held := int(float64(frames) * (step + off).Seconds() * 60)
		if updates < held-1 || updates > held {
			test.Errorf("%d frames of %v ran %d steps, want the %d their time holds", frames, step+off, updates, held)
		}
	}
}

// A step is any positive number of seconds, and a frame runs the steps its time holds, up to
// mostStepsPerFrame. Without that limit a program that gave its step in the wrong unit
// (nanoseconds as seconds) ran 250 million updates in a frame after a stall, 2.7 s each frame,
// and below about 3e-17 s, taking a step from the time left no longer changed the number, and
// the frame never ended.
func TestATinyStepDoesNotHangTheFrame(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	clock := stoppedClock(1e-20)
	clock.previous = clock.now().Add(-time.Second)
	done := make(chan error, 1)
	go func() { done <- clock.advance(app) }()
	select {
	case err := <-done:
		if err != nil {
			test.Fatal(err)
		}
	case <-time.After(time.Second):
		test.Fatalf("a frame with a step of 1e-20 s still runs after a second, %d updates so far", updates)
	}
}

// The limit cuts only steps no program means. A frame after a stall with a step of a millisecond
// still catches up its quarter of a second, 250 steps; and the time a limited frame could not run
// is dropped, so the next frame, with no time passed, runs none instead of another thousand.
func TestTheStepLimitCutsOnlyTinyStepsAndDropsTheirTimeLeft(test *testing.T) {
	updates := 0
	app := countingApplication(&updates)
	clock := stoppedClock(0.001)
	clock.previous = clock.now().Add(-time.Second)
	if err := clock.advance(app); err != nil || updates < 249 || updates > 250 { // 249: the last step's rounding
		test.Fatalf("a stall with steps of 1 ms ran %d steps (%v), want 250, a quarter of a second", updates, err)
	}
	updates = 0
	tiny := stoppedClock(1e-9)
	tiny.previous = tiny.now().Add(-time.Second)
	for range 2 {
		if err := tiny.advance(app); err != nil {
			test.Fatal(err)
		}
	}
	// the second frame may run one: a step shorter than a jitter snaps any frame to one step
	if updates > mostStepsPerFrame+1 {
		test.Errorf("two frames with steps of 1e-9 s, the second with no time passed, ran %d steps, want %d", updates, mostStepsPerFrame)
	}
}
