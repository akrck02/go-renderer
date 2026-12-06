package windowloop

import (
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/frameloop"
	"github.com/akrck02/go-renderer/input"
)

// A window whose loop and input are set up reads its sizes at every frame without allocating:
// GLFW's getters cost an allocation for each number they return through C, eight a frame before
// the sizes were kept (hunter b, round 67).
func TestAFrameOfAWatchedWindowReadsItsSizesWithoutAllocating(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	updates := 0
	app := countingApplication(&updates)
	app.Input = input.NewState()
	ForwardInput(window, app.Input)
	follower := followResizing(window, app, frameloop.NewClock(1), func() error { return nil })
	allocations := testing.AllocsPerRun(20, func() {
		if _, err := follower.advance(); err != nil {
			test.Fatal(err)
		}
	})
	if allocations != 0 {
		test.Errorf("a frame's sizes cost %v allocations, want 0", allocations)
	}
}

// The kept sizes follow the window: resized, its new size reaches the input state, and the size
// callback set before the sizes were watched (OpenGL's viewport, say) still runs.
func TestAWatchedWindowsResizeReachesItsInputAndEarlierCallbacks(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	earlierHeard := false
	window.SetFramebufferSizeCallback(func(*glfw.Window, int, int) { earlierHeard = true })
	state := input.NewState()
	ForwardInput(window, state)
	window.SetSize(500, 350)
	showFor(window, settleWait)
	UpdateSizes(window, state)
	if width, height := window.GetSize(); state.WindowWidth != width || state.WindowHeight != height {
		test.Errorf("the input state has %d × %d, the window is %d × %d", state.WindowWidth, state.WindowHeight, width, height)
	}
	if width, height := window.GetFramebufferSize(); state.FramebufferWidth != width || state.FramebufferHeight != height {
		test.Errorf("the input state's framebuffer is %d × %d, GLFW's %d × %d", state.FramebufferWidth, state.FramebufferHeight, width, height)
	}
	if !earlierHeard {
		test.Error("the framebuffer size callback set before the sizes were watched no longer runs")
	}
}

// A whole turn of the loop of a real window (events, update steps, a frame drawn), continuous or
// on demand, allocates nothing, now that its sizes are kept.
func TestATurnOfTheLoopAllocatesNothing(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	updates := 0
	app := countingApplication(&updates)
	app.Input = input.NewState()
	ForwardInput(window, app.Input)
	clock := frameloop.NewClock(1.0 / 120) // a step due at nearly every turn
	running := newLoop(window, app, clock, func() error { return nil })
	running.resize = followResizing(window, app, clock, func() error { return nil })
	for range 5 {
		if err := running.frame(); err != nil {
			test.Fatal(err)
		}
	}
	if allocations := testing.AllocsPerRun(20, func() { _ = running.frame() }); allocations != 0 {
		test.Errorf("a turn of the loop allocated %v times", allocations)
	}
	running.onDemand = true
	if allocations := testing.AllocsPerRun(20, func() { app.Input.RequestFrame(0); _ = running.frame() }); allocations != 0 {
		test.Errorf("a turn of the loop on demand allocated %v times", allocations)
	}
}
