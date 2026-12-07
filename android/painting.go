//go:build android

package android

/*
#include "activity.h"

// pixels is a surface's size; surface_pixels answers it by value, so Go passes C no address of
// its own variables, which cgo would move to the heap at every frame.
typedef struct { int width, height; } pixels;

static pixels surface_pixels(surface *opened) {
	pixels size;
	surface_size(opened, &size.width, &size.height);
	return size;
}
*/
import "C"

import (
	"sync"
	"time"

	"github.com/akrck02/go-renderer/frameloop"
)

// paintWhenDue runs the frame's update steps and draws, when a frame is wanted and the cap allows
// one.
func (current *activityWindow) paintWhenDue() error {
	if !current.open || !current.next.Asked || !current.limit.Begin(time.Now()) {
		return nil
	}
	current.next.Asked = false
	current.readInsets()
	state := current.app.Input
	width, height := state.FramebufferWidth, state.FramebufferHeight
	current.updateSizes()
	resized := state.FramebufferWidth != width || state.FramebufferHeight != height
	hadInput := state.Feed().HasInput()
	stepped, err := frameloop.StepFrame(current.clock, current.app, resized)
	if err != nil {
		return err
	}
	if state.Feed().BackUnanswered() {
		C.leave_program() // nothing in the program went back: it leaves, as phones' own do
	}
	behind := C.surface_behind(&current.surface) != 0
	if frameloop.PaintWanted(current.app, current.fresh, behind, stepped) {
		current.paint()
		frameloop.NoteFrameRequest(current.clock, current.app) // a frame asked for from Draw
	}
	// one drawn at the size before a rotation is drawn again, now the surface has the new one
	current.next.Asked = frameloop.FollowedAtOnce(current.app.DrawOnDemand, hadInput) || behind
	if delay, requested := state.Feed().TakeFrameRequest(); requested {
		current.next.RequestAt(time.Now().Add(delay))
	}
	return nil
}

// paint draws a frame and shows it. A draw that fails leaves the window empty, and Graphics says
// why.
func (current *activityWindow) paint() {
	if current.fresh && Graphics() == "" {
		text := description() + " · ES " + string(rune('0'+current.surface.version))
		graphics.Store(&text)
	}
	if err := current.draw(GL{}, current.fresh); err != nil {
		failure := "could not draw: " + err.Error()
		graphics.Store(&failure)
		return
	}
	current.fresh = false
	current.present()
}

// contextLost is what surface_present answers when the GPU lost the graphics context, and
// frameShown when the frame reached the screen.
const (
	contextLost = -1
	frameShown  = 1
)

// logFirstFrame logs once, to Android's log, when the program's first frame reaches the screen: with
// the lines written when the library loads and main starts, logcat's timestamps tell how long a
// start takes, which Android's own "Displayed" line does not (it counts the window's first,
// empty frame).
var logFirstFrame = sync.OnceFunc(func() { logInformation("the first frame is shown") })

// present shows the frame drawn. A context the GPU lost leaves the window black for as long as the
// window stays, so the surface is made again: the next frame is fresh, and the renderers are made
// again, as after a return from the background.
func (current *activityWindow) present() {
	result := C.surface_present(&current.surface)
	if result == frameShown {
		logFirstFrame()
		return
	}
	if result != contextLost {
		return // a swap that failed otherwise has no remedy here: the next frame swaps again
	}
	logError("the graphics context was lost: making it again")
	window := current.surface.window // surface_close forgets it
	current.closeSurface()
	current.openSurface(window)
}

// updateSizes tells the input state the framebuffer's size in pixels and the window's in layout
// pixels.
func (current *activityWindow) updateSizes() {
	size := C.surface_pixels(&current.surface)
	state, scale := current.app.Input, current.reader.scale
	state.FramebufferWidth, state.FramebufferHeight = int(size.width), int(size.height)
	state.WindowWidth, state.WindowHeight = int(float32(size.width)/scale), int(float32(size.height)/scale)
}
