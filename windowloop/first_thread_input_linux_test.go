package windowloop

import (
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/go-gl/glfw/v3.4/glfw"
)

// Hunter q, round 80: a window opened off the first thread hears the person's input on Linux, as
// the troubleshooting page says since 0edd653, not only its own size.

// inputWait is how long a window is given to hear an input after the X server is sent it.
const inputWait = 500 * time.Millisecond

// sendInput has the X server make an input, as a person would, through xdotool's XTest.
func sendInput(test *testing.T, window *glfw.Window, arguments ...string) {
	test.Helper()
	if output, err := exec.Command("xdotool", arguments...).CombinedOutput(); err != nil {
		test.Errorf("xdotool %v: %v %s", arguments, err, output)
	}
	showFor(window, inputWait)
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
		if glfw.GetPlatform() != glfw.PlatformX11 {
			skipped = "xdotool makes input only on X11"
			return
		}
		window, err := glfw.CreateWindow(400, 300, "input off the first thread", nil, nil)
		if err != nil {
			skipped = "no window: " + err.Error()
			return
		}
		defer forgetWindow(window)
		window.MakeContextCurrent()
		var moved, clicked, typed bool
		window.SetCursorPosCallback(func(*glfw.Window, float64, float64) { moved = true })
		window.SetMouseButtonCallback(func(_ *glfw.Window, button glfw.MouseButton, action glfw.Action, _ glfw.ModifierKey) {
			clicked = clicked || button == glfw.MouseButtonLeft && action == glfw.Press
		})
		window.SetKeyCallback(func(_ *glfw.Window, key glfw.Key, _ int, action glfw.Action, _ glfw.ModifierKey) {
			typed = typed || key == glfw.KeyA && action == glfw.Press
		})
		showFor(window, settleWait)
		x, y := window.GetPos()
		sendInput(test, window, "mousemove", fmt.Sprint(x+200), fmt.Sprint(y+150))
		sendInput(test, window, "click", "1")
		window.Focus()
		showFor(window, inputWait)
		sendInput(test, window, "key", "a")
		if !moved || !clicked || !typed {
			test.Errorf("off the first thread the window heard: moved %v, clicked %v, typed %v", moved, clicked, typed)
		}
	})
	if skipped != "" {
		test.Skip(skipped)
	}
}
