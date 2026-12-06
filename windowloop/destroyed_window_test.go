package windowloop

import (
	"runtime"
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"

	"github.com/akrck02/go-renderer/input"
)

// A program that forwards a window's input itself, without Run (a dialog, a second window),
// destroys the window when it is done with it. What windowloop kept of it must go too: the window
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
	if len(watchedSizes) != 1 || len(windowScales) != 1 {
		test.Errorf("%d windows' sizes and %d scales are kept, want only the open window's", len(watchedSizes), len(windowScales))
	}
}
