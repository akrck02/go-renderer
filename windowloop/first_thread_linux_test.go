package windowloop

import (
	"os"
	"runtime"
	"syscall"
	"testing"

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
