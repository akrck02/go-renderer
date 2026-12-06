package opengl_test

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/opengl"
	"github.com/akrck02/go-renderer/window"
)

// Hunter q, round 106: what a program's input state can still do once its window has closed.
// Run returns with GLFW stopped, but the state lives on in the program: a program that saves on
// quit, or runs its interface between two windows, keeps calling it.

// runOneFrame runs a window that draws one frame and stops, with an input state of its own.
func runOneFrame(test *testing.T, draw func(app *window.Application)) *window.Application {
	test.Helper()
	if os.Getenv("GO_RENDERER_SCREEN_TESTS") == "" {
		test.Skip("opens windows: run with GO_RENDERER_SCREEN_TESTS=1 (under xvfb-run)")
	}
	runtime.LockOSThread()
	test.Cleanup(runtime.UnlockOSThread)
	app := &window.Application{Options: window.Options{Title: "closed", Width: 200, Height: 150}, Input: input.NewState()}
	app.Draw = func(app *window.Application) error {
		draw(app)
		app.Stop = true
		return nil
	}
	if err := (&opengl.Window{}).Run(app); err != nil {
		test.Skip("no window: ", err)
	}
	return app
}

// panicOf runs some work and returns what it panicked with, or "" when it did not.
func panicOf(work func()) (message string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			message = fmt.Sprint(recovered)
		}
	}()
	work()
	return ""
}

// Once the window has closed there is no system clipboard to reach through it: the state answers
// as one without a clipboard does (ClipboardText "" and SetClipboardText nothing), not with a
// panic from a GLFW that has stopped.
func TestTheClipboardOfAClosedWindowAnswersAsNoClipboard(test *testing.T) {
	app := runOneFrame(test, func(app *window.Application) { app.Input.SetClipboardText("copied") })
	if message := panicOf(func() { app.Input.ClipboardText() }); message != "" {
		test.Errorf("ClipboardText after the window closed panics: %s", message)
	}
	if message := panicOf(func() { app.Input.SetClipboardText("saved on quit") }); message != "" {
		test.Errorf("SetClipboardText after the window closed panics: %s", message)
	}
}

// A window stopped from its own Draw draws no frame after it: the loop looks at Stop before
// the next frame, so Update and Draw are not run against a window on its way out.
func TestAWindowStoppedFromDrawDrawsNoFurtherFrame(test *testing.T) {
	frames := 0
	runOneFrame(test, func(app *window.Application) { frames++ })
	if frames != 1 {
		test.Errorf("a window that stopped in its first Draw drew %d frames", frames)
	}
}

// While the window is open the clipboard is the system's: what a program copies, it pastes back.
func TestTheClipboardOfAnOpenWindowKeepsWhatWasCopied(test *testing.T) {
	pasted := ""
	runOneFrame(test, func(app *window.Application) {
		app.Input.SetClipboardText("copied")
		pasted = app.Input.ClipboardText()
	})
	if pasted != "copied" {
		test.Errorf("pasted %q after copying %q", pasted, "copied")
	}
}
