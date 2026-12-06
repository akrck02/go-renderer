// Package windowloop runs a GLFW window's main loop for any drawing backend (OpenGL, Metal): the
// window's events, input, drawing on demand, the fixed-step update clock, frames asked for while
// the window is being resized, the pointer's shape and lock, and the whole screen. A window that
// draws on demand and stays idle for three seconds gives the memory the program no longer uses
// back to the system. A backend only has to draw and show a frame.
package windowloop

import (
	"time"

	"github.com/akrck02/go-renderer/frameloop"
	"github.com/akrck02/go-renderer/window"
	"github.com/go-gl/glfw/v3.4/glfw"
)

// loop is the state of a running window loop.
type loop struct {
	window    *glfw.Window
	app       *window.Application
	clock     *frameloop.Clock
	drawFrame func() error
	resize    *resizeFollower
	onDemand  bool
	followUp  bool // the next frame follows one with input (see waitForWork)

	cursorLock   CursorLock
	shapes       CursorShapes
	fullscreen   Fullscreen
	pad          gamePad
	titleCounter framesCounter
}

// Run calls the application's update steps and drawFrame until the window closes or the
// application stops. drawFrame draws and shows one frame; it may skip one that would look like
// the last (window.Callbacks.Unchanged). It must be called on the main thread.
func Run(glfwWindow *glfw.Window, app *window.Application, clock *frameloop.Clock, drawFrame func() error) error {
	running := newLoop(glfwWindow, app, clock, drawFrame)
	running.resize = followResizing(glfwWindow, app, clock, drawFrame)
	defer forgetWindow(glfwWindow)
	for !glfwWindow.ShouldClose() && !app.Stop {
		if err := running.frame(); err != nil {
			return err
		}
	}
	return nil
}

// newLoop is the loop of a window about to show. Its first frame is drawn without waiting for an
// event, as a follow-up is: on Wayland a window only appears once it has a frame, so a window
// that waited for an event first would wait for ever, unseen.
func newLoop(glfwWindow *glfw.Window, app *window.Application, clock *frameloop.Clock, drawFrame func() error) *loop {
	return &loop{window: glfwWindow, app: app, clock: clock, drawFrame: drawFrame,
		onDemand: app.DrawOnDemand && app.Input != nil, followUp: true, titleCounter: framesCounter{since: time.Now()}}
}

// frame runs one turn of the loop: events, update steps, and a frame when one is due.
func (running *loop) frame() error {
	if running.app.Input != nil {
		running.fullscreen.KeepDrawing(running.app.Input, time.Now())
	}
	woken := running.waitForEvents() // events first, so the frame drawn next is for the window as it is now
	if running.resize.failure != nil {
		return running.resize.failure
	}
	if running.app.Input != nil {
		if running.pad.read(running.app.Input) {
			woken, running.followUp = true, true // a pad moving is input, which GLFW does not see
		}
		if zoomChanged(running.window) {
			UpdateSizes(running.window, running.app.Input)
		}
	}
	if !woken {
		return nil // drawing on demand, a look at the pad found nothing to draw
	}
	stepped, err := running.resize.advance()
	if err != nil {
		return err
	}
	if !stepped {
		// a frame without a new step would repeat the last (drawing on demand, the frame is
		// asked for again when the step is due). The display may run faster than the updates,
		// and vsync alone does not hold the loop back on every system
		running.clock.SleepUntilNextStep()
		return nil
	}
	if err := running.drawFrame(); err != nil {
		return err
	}
	frameloop.NoteFrameRequest(running.clock, running.app) // a frame asked for from Draw
	running.applyRequests()
	running.updateTitle()
	return nil
}

// applyRequests does what the program asked of the window this frame: the cursor's lock and
// shape, and the whole screen.
func (running *loop) applyRequests() {
	state := running.app.Input
	if state == nil {
		return
	}
	running.cursorLock.Apply(running.window, state)
	running.shapes.Apply(running.window, state)
	running.fullscreen.Apply(running.window, state)
}
