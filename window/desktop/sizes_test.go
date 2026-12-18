package desktop

import (
	"math"
	"runtime"
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

// A program that forwards a window's input itself, without Run (a dialog, a second window),
// destroys the window when it is done with it. What this package kept of it must go too: the window
// itself, the callbacks set on it and the input state they hold, or each window opened and closed
// stays in memory for the rest of the program.
func TestADestroyedWindowsSizesAreForgotten(test *testing.T) {
	window := openScreenTestWindow(test, 400, 300)
	dialog, err := glfw.CreateWindow(200, 100, "dialog", nil, nil)
	if err != nil {
		test.Skip("no second window: ", err)
	}
	ForwardInput(dialog, input.NewState())
	dialog.Destroy()
	dialog = nil // let go of, as a program does
	runtime.GC()
	runtime.GC()
	ForwardInput(window, input.NewState())
	if len(keptWindows) != 1 {
		test.Errorf("%d windows are kept, want only the open window", len(keptWindows))
	}
}

// A window whose loop and input are set up reads its sizes at every frame without allocating:
// GLFW's getters cost an allocation for each number they return through C, eight a frame before
// the sizes were kept (hunter b, round 67).
func TestAFrameOfAWatchedWindowReadsItsSizesWithoutAllocating(test *testing.T) {
	glfwWindow := openScreenTestWindow(test, 400, 300)
	updates := 0
	app := countingApplication(&updates)
	app.Input = input.NewState()
	ForwardInput(glfwWindow, app.Input)
	follower := followResizing(glfwWindow, app, window.NewClock(1), func() error { return nil })
	allocations := testing.AllocsPerRun(20, func() {
		if _, _, err := follower.frame(window.Surface{}, func() error { return nil }); err != nil {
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
	glfwWindow := openScreenTestWindow(test, 400, 300)
	earlierHeard := false
	glfwWindow.SetFramebufferSizeCallback(func(*glfw.Window, int, int) { earlierHeard = true })
	state := input.NewState()
	ForwardInput(glfwWindow, state)
	glfwWindow.SetSize(500, 350)
	showFor(glfwWindow, settleWait)
	UpdateSizes(glfwWindow, state)
	if width, height := glfwWindow.GetSize(); state.WindowWidth != width || state.WindowHeight != height {
		test.Errorf("the input state has %d × %d, the glfwWindow is %d × %d", state.WindowWidth, state.WindowHeight, width, height)
	}
	if width, height := glfwWindow.GetFramebufferSize(); state.FramebufferWidth != width || state.FramebufferHeight != height {
		test.Errorf("the input state's framebuffer is %d × %d, GLFW's %d × %d", state.FramebufferWidth, state.FramebufferHeight, width, height)
	}
	if !earlierHeard {
		test.Error("the framebuffer size callback set before the sizes were watched no longer runs")
	}
}

// Hunter q, round 60: SetZoom with numbers at the edge.

// A zoom SetZoom takes gives a window a size that is a number of layout pixels, however small the
// zoom asked for: one so small that the window's width divided by it no longer fits an int would
// lay the interface out in a window of negative width.
func TestAZoomSetZoomTakesGivesTheWindowAPositiveSize(test *testing.T) {
	window := openScreenTestWindow(test, 800, 500)
	state := input.NewState()
	test.Cleanup(func() { SetZoom(1) })
	UpdateSizes(window, state)
	SetZoom(1e-20)
	UpdateSizes(window, state)
	if state.WindowWidth <= 0 || state.WindowHeight <= 0 {
		test.Errorf("at zoom %v the window is %d × %d layout pixels", Zoom(), state.WindowWidth, state.WindowHeight)
	}
}

// A zoom below smallestZoom is taken as smallestZoom, so a pinch that keeps zooming out stops
// there rather than being refused where it was.
func TestAZoomBelowTheSmallestIsTheSmallest(test *testing.T) {
	test.Cleanup(func() { SetZoom(1) })
	for _, factor := range []float64{1e-20, smallestZoom / 2} {
		SetZoom(1)
		SetZoom(factor)
		if Zoom() != smallestZoom {
			test.Errorf("SetZoom(%v) gave %v; want %v", factor, Zoom(), smallestZoom)
		}
	}
}

// Hunter q, round 62: the zoom's floor (c332f62).

// A pinch that zoomed out to the floor zooms back in from it: Zoom reports the zoom taken, not the
// one asked for, so a pinch that multiplies the zoom it reads moves at once when it turns.
func TestAPinchZoomsBackInFromTheFloorAtOnce(test *testing.T) {
	test.Cleanup(func() { SetZoom(1) })
	SetZoom(1)
	for range 20 {
		SetZoom(Zoom() / 2) // pinching out, well past the floor
	}
	SetZoom(Zoom() * 2) // the fingers turn
	if Zoom() != 2*smallestZoom {
		test.Errorf("one step in from the floor the zoom is %v; want %v", Zoom(), 2*smallestZoom)
	}
}

// The window's size and the cursor reach the input state in layout pixels, divided by the zoom.
// After SetZoom the next frame gets the window's size divided by the new zoom, but the cursor
// keeps the position the old zoom gave it until the pointer moves: a click right after zooming
// with the keyboard (control and plus) lands where the pointer was in the old layout.
func TestTheCursorFollowsTheZoomWithoutMoving(test *testing.T) {
	window := openScreenTestWindow(test, 800, 500)
	state := input.NewState()
	test.Cleanup(func() { SetZoom(1) })
	UpdateSizes(window, state)
	state.Feed().MoveCursor(400, 200) // the pointer in the middle, as the callback gives it at zoom 1
	SetZoom(2)
	UpdateSizes(window, state) // what the loop does when the zoom changed
	if state.WindowWidth != 400 {
		test.Fatalf("at zoom 2 the window is %d layout pixels wide, want 400", state.WindowWidth)
	}
	if state.CursorX != 200 || state.CursorY != 100 {
		test.Errorf("at zoom 2 the unmoved pointer is at %v, %v; want 200, 100", state.CursorX, state.CursorY)
	}
}

// The loop reads the window's events before it sees that the zoom changed. A pointer that moves
// in between reaches the cursor callback, which already divides by the new zoom; UpdateSizes then
// scales that position again, as if it were still in the old zoom's pixels: zooming with control
// and the wheel while the hand moves leaves the cursor at half its place until the next move.
func TestACursorMovedAfterTheZoomChangedIsNotScaledTwice(test *testing.T) {
	window := openScreenTestWindow(test, 800, 500)
	state := input.NewState()
	test.Cleanup(func() { SetZoom(1) })
	ForwardInput(window, state)
	SetZoom(2)
	window.SetCursorPos(400, 200) // the pointer moves before the loop's next look at the zoom
	showFor(window, settleWait)
	if state.CursorX != 200 {
		test.Skipf("the window system gave no motion for the moved pointer (cursor at %v)", state.CursorX)
	}
	UpdateSizes(window, state) // what the loop does next, as the zoom changed
	if state.CursorX != 200 || state.CursorY != 100 {
		test.Errorf("at zoom 2 the pointer at 400, 200 window pixels is at %v, %v; want 200, 100", state.CursorX, state.CursorY)
	}
}

// Zooming in and back out with the pointer still brings the cursor back to where it was.
func TestZoomingInAndOutBringsTheCursorBack(test *testing.T) {
	window := openScreenTestWindow(test, 800, 500)
	state := input.NewState()
	test.Cleanup(func() { SetZoom(1) })
	UpdateSizes(window, state)
	state.Feed().MoveCursor(333, 111)
	for _, factor := range []float64{1.25, 3, 1} {
		SetZoom(factor)
		UpdateSizes(window, state)
		UpdateSizes(window, state) // a second look with nothing changed moves nothing
	}
	const rounding = 1e-9 // the scaling multiplies by ratios, which floating point rounds
	if math.Abs(state.CursorX-333) > rounding || math.Abs(state.CursorY-111) > rounding {
		test.Errorf("after zooming in and out the pointer is at %v, %v; want 333, 111", state.CursorX, state.CursorY)
	}
}

// Each window keeps the zoom its sizes were given with: after SetZoom, a window whose sizes were
// given again does not make another's look up to date, so each loop gives its own window the new
// size.
func TestEachWindowFollowsTheZoomOnItsOwn(test *testing.T) {
	first, second := openScreenTestWindow(test, 800, 500), openScreenTestWindow(test, 600, 400)
	firstState, secondState := input.NewState(), input.NewState()
	test.Cleanup(func() { SetZoom(1) })
	UpdateSizes(first, firstState)
	UpdateSizes(second, secondState)
	SetZoom(2)
	UpdateSizes(first, firstState)
	if !zoomChanged(second) {
		test.Fatal("the second window's sizes were taken for up to date once the first had the new zoom")
	}
	UpdateSizes(second, secondState)
	if secondState.WindowWidth != 300 || zoomChanged(second) {
		test.Errorf("the second window is %d layout pixels wide at zoom 2, want 300", secondState.WindowWidth)
	}
}
