package opengl_test

import (
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/backend/opengl"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
	"github.com/akrck02/go-renderer/window/desktop"
)

// runOneFrame runs a window that draws one frame and stops, with an input state of its own. Run
// returns with GLFW stopped, but the state lives on in the program: a program that saves on quit,
// or runs its interface between two windows, keeps calling it after the window has closed.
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

// framesBeforeStopping is how many frames each window draws before its program stops it.
const framesBeforeStopping = 3

// goroutineSettleWait is how long goroutines that are ending are given to end.
const goroutineSettleWait = 2 * time.Second

// TestAWindowRunWhileAnotherGoroutineWakesItLeavesNoGoroutineBehind runs three windows one after
// another while Wake is called without pause from another goroutine, before, during and after
// each: Wake promises to be safe at any time, and a program that opens a window more than once
// must not gather goroutines.
func TestAWindowRunWhileAnotherGoroutineWakesItLeavesNoGoroutineBehind(test *testing.T) {
	if os.Getenv("GO_RENDERER_SCREEN_TESTS") == "" {
		test.Skip("opens windows: run with GO_RENDERER_SCREEN_TESTS=1 (under xvfb-run)")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	before := runtime.NumGoroutine()

	stopWaking := wakeWithoutPause()
	defer stopWaking() // also when a window cannot open and the test is skipped
	for range 3 {
		runStoppingWindow(test)
	}
	stopWaking()

	if after := settledGoroutines(before); after > before {
		test.Errorf("%d goroutines ran before the windows and %d after they closed", before, after)
	}
}

// wakeWithoutPause calls Wake from another goroutine until the returned function is called,
// which waits for it to end.
func wakeWithoutPause() (stop func()) {
	stopping, waking := make(chan struct{}), sync.WaitGroup{}
	waking.Go(func() {
		for {
			select {
			case <-stopping:
				return
			default:
				desktop.Wake()
			}
		}
	})
	var once sync.Once
	return func() {
		once.Do(func() { close(stopping); waking.Wait() })
	}
}

// runStoppingWindow runs a window that stops itself after a few frames.
func runStoppingWindow(test *testing.T) {
	frames := 0
	app := &window.Application{Options: window.Options{Title: "goroutines", Width: 200, Height: 150}, Input: input.NewState()}
	app.Draw = func(app *window.Application) error {
		frames++
		app.Stop = frames >= framesBeforeStopping
		return nil
	}
	if err := (&opengl.Window{}).Run(app); err != nil {
		test.Skip("no window: ", err)
	}
}

// settledGoroutines is how many goroutines run once those ending have had time to end.
func settledGoroutines(wanted int) int {
	deadline := time.Now().Add(goroutineSettleWait)
	for runtime.NumGoroutine() > wanted && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	return runtime.NumGoroutine()
}

// initialisedGL is the OpenGL binding the window loads with gl.Init. go-gl's other bindings
// (all-core, other versions) share the package name gl, so a tool that adds imports may pick one,
// and its functions, never loaded, crash at the first call only when a frame is drawn.
const initialisedGL = "github.com/go-gl/gl/v4.1-core/gl"

// Every file of the package calls OpenGL through the binding gl.Init loads.
func TestEveryFileCallsTheOpenGLBindingThatIsLoaded(test *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		test.Fatal(err)
	}
	for _, path := range paths {
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			test.Fatal(err)
		}
		for _, imported := range parsed.Imports {
			name, _ := strconv.Unquote(imported.Path.Value)
			if strings.HasPrefix(name, "github.com/go-gl/gl/") && name != initialisedGL {
				test.Errorf("%s imports %s, which is never loaded; use %s", path, name, initialisedGL)
			}
		}
	}
}
