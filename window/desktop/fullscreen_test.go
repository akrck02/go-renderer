package desktop

import (
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

func TestTheScreenThatHoldsMostOfAWindowIsTheOneItFills(test *testing.T) {
	// a window from 1800 to 2400 across: 120 on a screen 0 to 1920 wide, 480 on the next
	if first, second := overlap(1800, 2400, 0, 1920), overlap(1800, 2400, 1920, 3840); first != 120 || second != 480 {
		test.Fatalf("the window shares %d with the first screen and %d with the second", first, second)
	}
	if apart := overlap(0, 100, 200, 300); apart != 0 {
		test.Fatalf("spans apart share %d", apart)
	}
}

func TestAWindowKeepsDrawingWhileItSettlesIntoTheWholeScreen(test *testing.T) {
	changed := time.Now()
	fullscreen := Fullscreen{on: true, settlesBy: changed.Add(settleTime)}
	state := input.NewState()
	fullscreen.KeepDrawing(state, changed.Add(settleTime/2))
	if _, wanted := state.Feed().TakeFrameRequest(); !wanted {
		test.Error("a window settling into the whole screen asked for no frame")
	}
	fullscreen.KeepDrawing(state, changed.Add(settleTime))
	if _, wanted := state.Feed().TakeFrameRequest(); wanted {
		test.Error("a window that has settled still asks for frames")
	}
	var never Fullscreen
	never.KeepDrawing(state, changed)
	if _, wanted := state.Feed().TakeFrameRequest(); wanted {
		test.Error("a window that never changed asks for frames")
	}
}

// screenTests names the variable that runs the tests that take the screen.
const screenTests = "GO_RENDERER_SCREEN_TESTS"

const settleWait = time.Second

func TestAWindowComesBackFromTheWholeScreenAtItsSize(test *testing.T) {
	window := openScreenTestWindow(test, 800, 500)
	state := input.NewState()
	var fullscreen Fullscreen
	for round := 1; round <= 2; round++ {
		state.SetFullscreen(true)
		fullscreen.Apply(window, state)
		showFor(window, settleWait)
		state.SetFullscreen(false)
		fullscreen.Apply(window, state)
		showFor(window, settleWait)
		if width, height := window.GetSize(); width != 800 || height != 500 {
			test.Fatalf("after %d times on the whole screen the window is %d × %d, want 800 × 500", round, width, height)
		}
	}
}

func openScreenTestWindow(test *testing.T, width, height int) *glfw.Window {
	test.Helper()
	if os.Getenv(screenTests) == "" {
		test.Skip("takes the screen: run with " + screenTests + "=1")
	}
	runtime.LockOSThread()
	test.Cleanup(runtime.UnlockOSThread)
	if err := glfw.Init(); err != nil {
		test.Skip("no window system: ", err)
	}
	test.Cleanup(glfw.Terminate)
	window, err := glfw.CreateWindow(width, height, "screen test", nil, nil)
	if err != nil {
		test.Skip("no window: ", err)
	}
	test.Cleanup(func() { forgetWindow(window) }) // GLFW may hand a later test's window the same address
	window.MakeContextCurrent()
	showFor(window, settleWait)
	return window
}

// showFor shows frames for a while: a Wayland window takes its size only once it has one.
func showFor(window *glfw.Window, duration time.Duration) {
	const eventWaitSeconds = 0.01
	for end := time.Now().Add(duration); time.Now().Before(end); {
		glfw.WaitEventsTimeout(eventWaitSeconds)
		window.SwapBuffers()
	}
}
