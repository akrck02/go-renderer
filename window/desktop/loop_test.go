package desktop

import (
	"slices"
	"testing"
	"time"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

// countingApplication is an application that counts its update steps.
func countingApplication(updates *int) *window.Application {
	return &window.Application{Callbacks: window.Callbacks{Update: func(*window.Application, float64) error {
		*updates++
		return nil
	}}}
}

// followerOf is a resize follower of a window whose framebuffer has the size in size.
func followerOf(app *window.Application, size *[2]int) *resizeFollower {
	return &resizeFollower{
		framebufferSize: func() (int, int) { return size[0], size[1] },
		app:             app,
		clock:           window.NewClock(1), // one step a second: none is due in a test
	}
}

func TestAWindowThatChangedSizeIsUpdatedBeforeItsStepIsDue(test *testing.T) {
	updates := 0
	size := [2]int{800, 600}
	follower := followerOf(countingApplication(&updates), &size)
	follower.width, follower.height = size[0], size[1] // a window that has drawn at its size, owing no step
	size = [2]int{1024, 600}
	if _, _, err := follower.frame(window.Surface{}, func() error { return nil }); err != nil {
		test.Fatal(err)
	}
	if updates != 1 {
		test.Fatalf("a new size ran %d update steps, want one borrowed step", updates)
	}
	if _, _, err := follower.frame(window.Surface{}, func() error { return nil }); err != nil {
		test.Fatal(err)
	}
	if updates != 1 {
		test.Fatalf("the same size ran another step before one was due")
	}
	size = [2]int{1280, 600}
	if _, _, err := follower.frame(window.Surface{}, func() error { return nil }); err != nil {
		test.Fatal(err)
	}
	if updates != 1 {
		test.Fatalf("a second size before the borrowed step was paid back ran %d steps, want it to wait", updates)
	}
}

// advance tells the loop whether a step ran, since a frame without one would repeat the last: a
// borrowed step counts, and so does a step owed but not yet paid back, which does not.
func TestTheFollowerTellsWhetherAStepRan(test *testing.T) {
	updates := 0
	size := [2]int{800, 600}
	follower := followerOf(countingApplication(&updates), &size)
	follower.width, follower.height = size[0], size[1]
	if stepped, _, _ := follower.frame(window.Surface{}, func() error { return nil }); stepped {
		test.Error("no step was due at the same size, yet the follower says one ran")
	}
	size = [2]int{1024, 600}
	if stepped, _, _ := follower.frame(window.Surface{}, func() error { return nil }); !stepped {
		test.Error("a borrowed step at a new size ran, yet the follower says none did")
	}
	size = [2]int{1280, 600}
	if stepped, _, _ := follower.frame(window.Surface{}, func() error { return nil }); stepped {
		test.Error("a second size while the borrowed step is owed ran no step, yet the follower says one did")
	}
}

func TestTheFramesPerSecondAreCountedOnceASecond(test *testing.T) {
	start := time.Unix(0, 0)
	counter := framesCounter{since: start}
	for frame := 1; frame < 60; frame++ {
		if _, due := counter.count(start.Add(time.Duration(frame) * time.Second / 60)); due {
			test.Fatalf("frame %d reported before a second passed", frame)
		}
	}
	frames, due := counter.count(start.Add(time.Second))
	if !due || frames != 60 {
		test.Fatalf("after a second: %d frames, due %v", frames, due)
	}
	if title := framesTitle("Island", "1.0", frames); title != "Island 1.0   |   60 FPS" {
		test.Fatalf("title %q", title)
	}
}

// pretendWindow records what waiting for work asked of it.
type pretendWindow struct {
	wokenEarly, input      bool
	released, sleptForever bool
	polled                 bool
	waits                  []time.Duration
}

func (window *pretendWindow) poll() { window.polled = true }
func (window *pretendWindow) waitAtMost(duration time.Duration) bool {
	window.waits = append(window.waits, duration)
	return !window.wokenEarly
}
func (window *pretendWindow) waitForever()   { window.sleptForever = true }
func (window *pretendWindow) hadInput() bool { return window.input }
func (window *pretendWindow) release()       { window.released = true }

func TestAnIdleWindowGivesItsMemoryBackThenSleepsOn(test *testing.T) {
	window := &pretendWindow{}
	sleepReleasingMemory(window)
	if !window.released || !window.sleptForever {
		test.Errorf("an idle window released %v and slept on %v", window.released, window.sleptForever)
	}
}

func TestAWindowWokenBeforeItIsIdleDrawsWithoutReleasing(test *testing.T) {
	for _, window := range []*pretendWindow{{wokenEarly: true}, {input: true}} {
		sleepReleasingMemory(window)
		if window.released || window.sleptForever {
			test.Errorf("a window woken (early %v, input %v) released memory or slept on", window.wokenEarly, window.input)
		}
	}
}

func TestANewSizeRunsTheBackendsCallbackThenDraws(test *testing.T) {
	var happened []string
	previous := func(_ *glfw.Window, width, height int) { happened = append(happened, "viewport") }
	afterSizeChange(previous, nil, 800, 600, func() { happened = append(happened, "draw") })
	afterSizeChange(nil, nil, 800, 600, func() { happened = append(happened, "draw") })
	if want := []string{"viewport", "draw", "draw"}; !slices.Equal(happened, want) {
		test.Errorf("%v, want %v", happened, want)
	}
}

func TestAWindowDrawingOnDemandDrawsItsFirstFrameWithoutWaiting(test *testing.T) {
	app := &window.Application{Options: window.Options{DrawOnDemand: true}, Input: input.NewState()}
	if running := newLoop(nil, app, window.NewClock(1), nil); !running.followUp {
		test.Fatal("the first frame waits for an event, which a Wayland window never gets before it shows")
	}
}

// GLFW raises no event for a game pad, so a window that draws on demand and sleeps until an
// event would never see a button pressed. While a pad is connected it must look at it on a clock,
// and a look that finds nothing else is no frame.

func TestAConnectedPadKeepsAnIdleWindowLookingAtItOnAClock(test *testing.T) {
	window := &pretendWindow{}
	followUp, woken := waitForWork(window, input.NewState(), false, true)
	if window.sleptForever || len(window.waits) != 1 || window.waits[0] != padLookInterval {
		test.Fatalf("with a pad connected an idle window waited %v (for ever: %v); want one wait of %v",
			window.waits, window.sleptForever, padLookInterval)
	}
	if followUp || woken {
		test.Fatalf("a look at the pad that nothing else interrupted asked for a frame (follow-up %v, woken %v)", followUp, woken)
	}
}

func TestWithoutAPadAnIdleWindowSleepsUntilAnEvent(test *testing.T) {
	window := &pretendWindow{}
	if _, woken := waitForWork(window, input.NewState(), false, false); !window.sleptForever || !woken {
		test.Fatalf("without a pad an idle window slept for ever %v, woken %v", window.sleptForever, woken)
	}
}

func TestAFrameAskedForLaterStaysAskedForAfterALookAtThePad(test *testing.T) {
	window, state := &pretendWindow{}, input.NewState()
	start := time.Unix(1000, 0)
	state.Now = func() time.Time { return start }
	state.RequestFrame(time.Second)
	waitForWork(window, state, false, true)
	if delay, wanted := state.Feed().TakeFrameRequest(); !wanted || delay != time.Second {
		test.Fatalf("after the look the frame asked for in a second is wanted %v, in %v", wanted, delay)
	}
	if len(window.waits) != 1 || window.waits[0] != padLookInterval {
		test.Fatalf("waited %v; want one look at the pad", window.waits)
	}
}

// A whole turn of the loop of a real window (events, update steps, a frame drawn), continuous or
// on demand, allocates nothing, now that its sizes are kept.
func TestATurnOfTheLoopAllocatesNothing(test *testing.T) {
	glfwWindow := openScreenTestWindow(test, 400, 300)
	updates := 0
	app := countingApplication(&updates)
	app.Input = input.NewState()
	ForwardInput(glfwWindow, app.Input)
	clock := window.NewClock(1.0 / 120) // a step due at nearly every turn
	running := newLoop(glfwWindow, app, clock, func() error { return nil })
	running.resize = followResizing(glfwWindow, app, clock, func() error { return nil })
	for range 5 {
		if err := running.frame(); err != nil {
			test.Fatal(err)
		}
	}
	if allocations := turnsAllocations(func() { _ = running.frame() }); allocations != 0 {
		test.Errorf("%d turns of the loop allocated %v times", turnsCounted, allocations)
	}
	running.onDemand = true
	if allocations := turnsAllocations(func() { app.Input.RequestFrame(0); _ = running.frame() }); allocations != 0 {
		test.Errorf("%d turns of the loop on demand allocated %v times", turnsCounted, allocations)
	}
}

// turnsCounted are the loop's turns counted together in one run: AllocsPerRun divides what it
// counts by its runs, rounding down, so one turn a run would hide an allocation made every few.
const turnsCounted = 100

// turnsAllocations counts what turnsCounted turns of a loop allocate, all of them together.
func turnsAllocations(turn func()) float64 {
	return testing.AllocsPerRun(3, func() {
		for range turnsCounted {
			turn()
		}
	})
}
