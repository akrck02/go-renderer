package windowloop

import (
	"github.com/akrck02/go-renderer/frameloop"
	"github.com/akrck02/go-renderer/window"
	"github.com/go-gl/glfw/v3.4/glfw"
)

// resizeFollower keeps a window's content in step with its size. While a window is being resized,
// some systems (macOS) hold the program inside glfw.PollEvents until the mouse is let go, so the
// main loop draws nothing and the window shows a stretched or empty frame: it flickers. The
// follower draws from the window's refresh and size callbacks meanwhile, after an update step at the new
// size so an interface lays itself out again.
type resizeFollower struct {
	framebufferSize func() (width, height int)
	updateSizes     func() // copies the window's sizes into the input state
	app             *window.Application
	clock           *frameloop.Clock
	width, height   int   // the framebuffer size the last update step saw
	failure         error // an error of a frame drawn from a callback, for the main loop to return
}

// followResizing installs the refresh callback; an error drawing in it lands in the follower's
// failure for the main loop to return.
func followResizing(glfwWindow *glfw.Window, app *window.Application, clock *frameloop.Clock, drawFrame func() error) *resizeFollower {
	watchSizes(glfwWindow) // before the size callback below, which runs it
	follower := &resizeFollower{framebufferSize: func() (int, int) { return FramebufferSize(glfwWindow) }, app: app, clock: clock}
	if app.Input != nil {
		follower.updateSizes = func() { UpdateSizes(glfwWindow, app.Input) }
	}
	draw := func() {
		if follower.failure != nil {
			return
		}
		if _, err := follower.advance(); err != nil {
			follower.failure = err
			return
		}
		follower.failure = drawFrame()
	}
	glfwWindow.SetRefreshCallback(func(*glfw.Window) { draw() })
	// macOS asks for a refresh only when AppKit paints the view, which it never does for a view that
	// hosts a Metal layer; the new size does arrive at every step of a resize, so draw then too.
	var previous glfw.FramebufferSizeCallback
	previous = glfwWindow.SetFramebufferSizeCallback(func(resized *glfw.Window, width, height int) {
		afterSizeChange(previous, resized, width, height, draw)
	})
	return follower
}

// afterSizeChange runs the size callback the backend installed (OpenGL's viewport), then draws:
// in that order, so the frame is drawn for the new size.
func afterSizeChange(previous glfw.FramebufferSizeCallback, resized *glfw.Window, width, height int, draw func()) {
	if previous != nil {
		previous(resized, width, height)
	}
	draw()
}

// advance runs the update steps that are due, and tells whether one ran, by frameloop.StepFrame's
// rule: when the window changed size and no step is due, it runs one anyway, borrowed from the
// next frame's time, so what is drawn is laid out for the new size.
func (follower *resizeFollower) advance() (stepped bool, err error) {
	width, height := follower.framebufferSize()
	if follower.updateSizes != nil {
		follower.updateSizes()
	}
	resized := width != follower.width || height != follower.height
	follower.width, follower.height = width, height
	return frameloop.StepFrame(follower.clock, follower.app, resized)
}
