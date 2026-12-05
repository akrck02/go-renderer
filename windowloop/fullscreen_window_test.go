package windowloop

import (
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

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
