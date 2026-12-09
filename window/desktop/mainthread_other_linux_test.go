package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/go-gl/glfw/v3.4/glfw"
)

// offTheFirstThread runs work on a thread that is not the program's first, and waits for it. Go
// may hand a new goroutine the first thread; then that goroutine holds it while another works.
func offTheFirstThread(test *testing.T, work func()) {
	test.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if syscall.Gettid() == os.Getpid() {
			offTheFirstThread(test, work) // locked here, the first thread cannot take it
			return
		}
		work()
	}()
	<-done
}

// On Linux any thread may run the window loop, so NotOnMainThread never appears there, as the
// troubleshooting page says.
func TestOnLinuxEveryThreadMayRunTheWindowLoop(test *testing.T) {
	offTheFirstThread(test, func() {
		if !OnMainThread() {
			test.Error("OnMainThread says no off the first thread on Linux")
		}
	})
}

// The proof that Linux needs no first thread: a window opened off it is resized and hears of it.
func TestALinuxWindowHearsItsEventsOffTheFirstThread(test *testing.T) {
	if os.Getenv(screenTests) == "" {
		test.Skip("takes the screen: run with " + screenTests + "=1")
	}
	skipped := "" // why the window could not open: Skip works only on the test's own goroutine
	offTheFirstThread(test, func() {
		if err := glfw.Init(); err != nil {
			skipped = "no window system: " + err.Error()
			return
		}
		defer glfw.Terminate()
		window, err := glfw.CreateWindow(400, 300, "first thread test", nil, nil)
		if err != nil {
			skipped = "no window: " + err.Error()
			return
		}
		defer forgetWindow(window)
		window.MakeContextCurrent()
		resized := false
		window.SetSizeCallback(func(_ *glfw.Window, width, height int) { resized = width == 500 && height == 350 })
		showFor(window, settleWait)
		window.SetSize(500, 350)
		showFor(window, settleWait)
		if !resized {
			test.Error("a window opened off the first thread was resized, but never heard of it")
		}
	})
	if skipped != "" {
		test.Skip(skipped)
	}
}

// Hunter q, round 80: a window opened off the first thread hears the person's input on Linux, as
// the troubleshooting page says since 0edd653, not only its own size.

// inputDeadline is how long a window is given to hear an input, sent again until it does. A
// loaded machine delays the X server's events, and other tests' windows on the same server may
// take the keyboard's focus, so one input and a fixed pause are not enough.
const inputDeadline = 10 * time.Second

// inputRetry is how long the window waits for an input before it is sent again.
const inputRetry = 300 * time.Millisecond

// untilHeard sends an input through send, as a person would, until heard says the window heard
// it or the deadline passes, and tells whether it did.
func untilHeard(window *glfw.Window, send func() error, heard func() bool) (bool, error) {
	const eventWaitSeconds = 0.01
	for deadline := time.Now().Add(inputDeadline); time.Now().Before(deadline); {
		if err := send(); err != nil {
			return false, err
		}
		for retry := time.Now().Add(inputRetry); time.Now().Before(retry) && !heard(); {
			glfw.WaitEventsTimeout(eventWaitSeconds)
			window.SwapBuffers()
		}
		if heard() {
			return true, nil
		}
	}
	return false, nil
}

// xdotool has the X server make an input through XTest.
func xdotool(arguments ...string) error {
	if output, err := exec.Command("xdotool", arguments...).CombinedOutput(); err != nil {
		return fmt.Errorf("xdotool %v: %w %s", arguments, err, output)
	}
	return nil
}

// A window opened off the first thread on X11 hears the pointer move, a button and a key that the
// X server makes for it.
func TestALinuxWindowHearsInputOffTheFirstThread(test *testing.T) {
	if os.Getenv(screenTests) == "" {
		test.Skip("takes the screen: run with " + screenTests + "=1")
	}
	if _, err := exec.LookPath("xdotool"); err != nil {
		test.Skip("needs xdotool to make input")
	}
	skipped := "" // why, when the window cannot be opened: Skip belongs to the test's own goroutine
	offTheFirstThread(test, func() {
		if err := glfw.Init(); err != nil {
			skipped = "no window system: " + err.Error()
			return
		}
		defer glfw.Terminate()
		window, why := openX11Window()
		if why != "" {
			skipped = why
			return
		}
		defer forgetWindow(window)
		heard, err := sendInput(window)
		if err != nil {
			test.Error(err)
			return
		}
		if !heard.moved || !heard.clicked || !heard.typed {
			test.Errorf("off the first thread the window heard: %+v", heard)
		}
	})
	if skipped != "" {
		test.Skip(skipped)
	}
}

// openX11Window opens a window with its context current, or says why it cannot: xdotool makes
// input only on X11. GLFW must be initialised.
func openX11Window() (*glfw.Window, string) {
	if glfw.GetPlatform() != glfw.PlatformX11 {
		return nil, "xdotool makes input only on X11"
	}
	window, err := glfw.CreateWindow(400, 300, "input off the first thread", nil, nil)
	if err != nil {
		return nil, "no window: " + err.Error()
	}
	window.MakeContextCurrent()
	return window, ""
}

// heardInput is what a window heard of the input sent to it.
type heardInput struct{ moved, clicked, typed bool }

// listen has a window note in heard the pointer moving, the left button pressed and A typed.
func listen(window *glfw.Window, heard *heardInput) {
	window.SetCursorPosCallback(func(*glfw.Window, float64, float64) { heard.moved = true })
	window.SetMouseButtonCallback(func(_ *glfw.Window, button glfw.MouseButton, action glfw.Action, _ glfw.ModifierKey) {
		heard.clicked = heard.clicked || button == glfw.MouseButtonLeft && action == glfw.Press
	})
	window.SetKeyCallback(func(_ *glfw.Window, key glfw.Key, _ int, action glfw.Action, _ glfw.ModifierKey) {
		heard.typed = heard.typed || key == glfw.KeyA && action == glfw.Press
	})
}

// sendInput moves the pointer over the window, clicks and types A there, each until the window
// hears it or inputDeadline passes, and gives what it heard.
func sendInput(window *glfw.Window) (heardInput, error) {
	var heard heardInput
	listen(window, &heard)
	showFor(window, settleWait)
	x, y := window.GetPos()
	// Another test's window on the same X server may lie over this one or hold the keyboard: each
	// input is sent again after raising and focusing this window (GLFW raises a window it
	// focuses), and the pointer moves by a pixel each time, so a move is always news.
	raised := func(send func() error) func() error {
		return func() error { window.Focus(); showFor(window, inputRetry); return send() }
	}
	nudge := 0
	move := func() error {
		nudge = 1 - nudge
		return xdotool("mousemove", fmt.Sprint(x+200+nudge), fmt.Sprint(y+150))
	}
	_, err := untilHeard(window, raised(move), func() bool { return heard.moved })
	if err == nil {
		_, err = untilHeard(window, raised(func() error { return xdotool("click", "1") }), func() bool { return heard.clicked })
	}
	if err == nil {
		_, err = untilHeard(window, raised(func() error { return xdotool("key", "a") }), func() bool { return heard.typed })
	}
	return heard, err
}
