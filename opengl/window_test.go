package opengl

import (
	"os"
	"runtime"
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"
	"github.com/go-gl/glfw/v3.4/glfw"
)

// openTestContext opens a hidden window with an OpenGL context of a size, for the test's thread.
func openTestContext(test testing.TB, width, height int) {
	test.Helper()
	if testing.Short() || os.Getenv("DISPLAY") == "" && runtime.GOOS == "linux" {
		test.Skip("needs a display")
	}
	runtime.LockOSThread()
	test.Cleanup(runtime.UnlockOSThread)
	if err := glfw.Init(); err != nil {
		test.Skip("no window system: ", err)
	}
	glfw.WindowHint(glfw.Visible, glfw.False)
	glfw.WindowHint(glfw.ContextVersionMajor, 4)
	glfw.WindowHint(glfw.ContextVersionMinor, 1)
	glfw.WindowHint(glfw.OpenGLProfile, glfw.OpenGLCoreProfile)
	glfw.WindowHint(glfw.OpenGLForwardCompatible, glfw.True)
	window, err := glfw.CreateWindow(width, height, "lights", nil, nil)
	if err != nil {
		test.Skip("no OpenGL 4.1 window: ", err)
	}
	test.Cleanup(window.Destroy)
	window.MakeContextCurrent()
	if err := gl.Init(); err != nil {
		test.Fatal(err)
	}
}

// openSecondContext opens another hidden window, with a context of its own, and makes it current.
func openSecondContext(test *testing.T) *glfw.Window {
	test.Helper()
	window, err := glfw.CreateWindow(texturedWidth, texturedHeight, "second", nil, nil)
	if err != nil {
		test.Skip("no second OpenGL 4.1 window: ", err)
	}
	test.Cleanup(window.Destroy)
	window.MakeContextCurrent()
	return window
}
