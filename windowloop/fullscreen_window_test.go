package windowloop

import (
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

// screenTests names the variable that lets tests take the screen: they show a window and put it
// on the whole screen, so they run only when asked, on a desktop.
const screenTests = "GO_RENDERER_SCREEN_TESTS"

// settleWait is how long a test lets the system give a window its size.
const settleWait = time.Second

// A window put on the whole screen and back comes back at the size it had, every time. On Wayland
// it came back a title bar shorter each time.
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

// openScreenTestWindow opens a window that shows, for a test that needs the screen.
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
	window.MakeContextCurrent()
	showFor(window, settleWait)
	return window
}

// showFor handles the window's events and shows its frames for a while: a Wayland window takes
// its size only once it has a frame.
func showFor(window *glfw.Window, duration time.Duration) {
	const eventWait = 0.01 // seconds
	for end := time.Now().Add(duration); time.Now().Before(end); {
		glfw.WaitEventsTimeout(eventWait)
		window.SwapBuffers()
	}
}
