//go:build js && wasm

package browser

import (
	"fmt"
	"runtime/debug"
	"sync"
	"syscall/js"
	"time"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/frameloop"
	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

// Run drives an application in the canvas until it sets Stop: update steps at the fixed step and
// drawFrame to draw one, called from requestAnimationFrame. With DrawOnDemand it asks for a frame
// only when something happens (an event, a size change, Input.RequestFrame, Wake) and the page
// otherwise does nothing; without it, it draws after every update step, as on the desktop.
// Frames that Application.Unchanged says would repeat the last one are not drawn.
//
// It blocks the calling goroutine, which keeps a WebAssembly program alive (main must not
// return while the page shows it).
func Run(canvas *Canvas, app *window.Application, drawFrame func() error) error {
	if app.Input == nil {
		app.Input = input.NewState()
	}
	loop := &frameLoop{canvas: canvas, app: app, drawFrame: drawFrame, clock: frameloop.NewClock(app.FixedStepSeconds),
		onDemand: app.DrawOnDemand, done: make(chan error, 1)}
	canvas.Attach(app.Input)
	canvas.changed = loop.request
	loop.frameCallback = js.FuncOf(func(js.Value, []js.Value) any {
		loop.frame()
		return nil
	})
	loop.timerCallback = js.FuncOf(func(js.Value, []js.Value) any {
		loop.timerPending = false
		loop.request()
		return nil
	})
	running.Lock()
	current = loop
	running.Unlock()
	loop.request()
	return <-loop.done
}

// Stop ends the running program's loop after one more frame, so that Run returns: for a page that
// takes the canvas away (an application of the page's own leaving the screen). Its listeners are
// taken off the page. The last frame runs at once, not at the next animation frame, which a hidden
// page never gives; called during a frame, that frame is the last. Safe from any goroutine.
func Stop() {
	loop := currentLoop()
	if loop == nil {
		return
	}
	loop.app.Stop = true
	if loop.takeLastFrame() {
		loop.frame()
	}
}

// takeLastFrame tells whether Stop must run the last frame itself: no frame is running and the loop
// has not ended. An animation frame already asked for is called off, as the last frame replaces it.
func (loop *frameLoop) takeLastFrame() bool {
	loop.mutex.Lock()
	defer loop.mutex.Unlock()
	if loop.framing || loop.stopped {
		return false
	}
	if loop.scheduled {
		js.Global().Call("cancelAnimationFrame", loop.frameRequest)
		loop.scheduled = false
	}
	return true
}

// Wake makes a canvas that draws on demand draw a frame now: for a program whose data changes on
// another goroutine (a fetch finishing). Safe from any goroutine.
func Wake() {
	if loop := currentLoop(); loop != nil {
		loop.request()
	}
}

var (
	running sync.Mutex
	current *frameLoop
)

// currentLoop is the loop Run is running now, or nil, read safely from any goroutine.
func currentLoop() *frameLoop {
	running.Lock()
	defer running.Unlock()
	return current
}

// frameLoop is the state of Run between animation frames.
type frameLoop struct {
	canvas        *Canvas
	app           *window.Application
	drawFrame     func() error
	clock         *frameloop.Clock
	onDemand      bool
	frameCallback js.Func
	timerCallback js.Func
	done          chan error
	drew          bool // a frame was drawn: an error Run ends with is one of a program that had started

	mutex         sync.Mutex
	scheduled     bool     // an animation frame is already asked for
	frameRequest  js.Value // the browser's number for that frame, to call it off
	framing       bool     // a frame is running
	timerPending  bool     // a timer for a frame asked with RequestFrame is running
	timerDeadline time.Time
	timer         js.Value
	stopped       bool
}

// request asks the browser for an animation frame, once however many times it is called before
// the frame comes.
func (loop *frameLoop) request() {
	loop.mutex.Lock()
	defer loop.mutex.Unlock()
	if loop.scheduled || loop.stopped {
		return
	}
	loop.scheduled = true
	loop.frameRequest = js.Global().Call("requestAnimationFrame", loop.frameCallback)
}

// frame runs in an animation frame: the update steps due, then drawing.
func (loop *frameLoop) frame() {
	loop.mutex.Lock()
	if loop.stopped {
		loop.mutex.Unlock()
		return // a frame the browser had begun when Stop ran the last one
	}
	loop.scheduled, loop.framing = false, true
	loop.mutex.Unlock()
	defer loop.endFrame()
	defer loop.finishOnPanic()
	hadInput := loop.app.Input.Feed().HasInput()
	stepped, err := loop.step()
	if err != nil {
		loop.finish(err)
		return
	}
	// a canvas is never fresh nor behind its size: the browser keeps its picture and resizes it
	if frameloop.PaintWanted(loop.app, false, false, stepped) {
		if err := loop.drawFrame(); err != nil {
			loop.finish(err)
			return
		}
		loop.drew = true
		frameloop.NoteFrameRequest(loop.clock, loop.app) // a frame asked for from Draw
	}
	loop.canvas.window.showCursor(loop.canvas.element, loop.canvas.asked())
	loop.canvas.answerRequests(false)
	if loop.app.Stop {
		loop.finish(nil)
		return
	}
	loop.scheduleNext(hadInput)
}

// finishOnPanic ends Run with FramePanicked when the frame panicked. Left alone, the panic would
// end the program inside the browser's callback: Run would never return, and the program could
// not tell the page why it stopped.
func (loop *frameLoop) finishOnPanic() {
	if value := recover(); value != nil {
		loop.finishWithPanic(FramePanicked, value)
	}
}

// finishRunOnPanic is finishOnPanic for the program's code that the page's events run outside a
// frame (OnRestored's remake): the running Run ends with RemakePanicked. With no Run running, the
// panic goes on.
func finishRunOnPanic() {
	value := recover()
	if value == nil {
		return
	}
	loop := currentLoop()
	if loop == nil {
		panic(value)
	}
	loop.finishWithPanic(RemakePanicked, value)
}

// finishWithPanic writes a panic's stack to the console and ends Run with code and its value.
func (loop *frameLoop) finishWithPanic(code *failure.Code, value any) {
	// println writes at once; writing to os.Stderr here would wait on a JavaScript callback, which
	// cannot run while this one does.
	println("panic: " + fmt.Sprint(value) + "\n\n" + string(debug.Stack()))
	loop.finish(failure.Wrap(code, fmt.Sprint(value), nil))
}

// endFrame marks that no frame is running any more.
func (loop *frameLoop) endFrame() {
	loop.mutex.Lock()
	loop.framing = false
	loop.mutex.Unlock()
}

// step runs the update steps the elapsed time requires, and tells whether any ran.
func (loop *frameLoop) step() (bool, error) {
	return frameloop.StepFrame(loop.clock, loop.app, false)
}

// scheduleNext decides when the next frame comes. Continuously, at the next animation frame. On
// demand: right away after a frame with input (what depends on the new layout, like the look of
// the control under the pointer, catches up), at the time a frame was asked for, or when the next
// event arrives.
func (loop *frameLoop) scheduleNext(hadInput bool) {
	if !loop.onDemand || hadInput {
		loop.request()
		return
	}
	delay, wanted := loop.app.Input.Feed().TakeFrameRequest()
	if !wanted {
		return
	}
	if delay <= 0 {
		loop.request()
		return
	}
	loop.requestAfter(delay)
}

// requestAfter asks for a frame after a delay (a caret's next blink), keeping one timer: the
// one that fires first.
func (loop *frameLoop) requestAfter(delay time.Duration) {
	deadline := time.Now().Add(delay)
	if loop.timerPending && !deadline.Before(loop.timerDeadline) {
		return
	}
	if loop.timerPending {
		js.Global().Call("clearTimeout", loop.timer)
	}
	loop.timerPending, loop.timerDeadline = true, deadline
	loop.timer = js.Global().Call("setTimeout", loop.timerCallback, delay.Milliseconds())
}

// finish ends the loop, from inside its last frame (no other frame is asked for): it lets go of the
// page, a timer still pending and its own callbacks.
func (loop *frameLoop) finish(err error) {
	loop.mutex.Lock()
	loop.stopped = true
	if loop.scheduled { // finishing outside a frame (a remake that panicked): its next one is off
		js.Global().Call("cancelAnimationFrame", loop.frameRequest)
		loop.scheduled = false
	}
	loop.mutex.Unlock()
	if err != nil && loop.drew {
		err = stoppedAfterDrawing{err}
	}
	if loop.timerPending {
		js.Global().Call("clearTimeout", loop.timer)
		loop.timerPending = false
	}
	loop.canvas.Detach()
	loop.frameCallback.Release()
	loop.timerCallback.Release()
	running.Lock()
	if current == loop {
		current = nil
	}
	running.Unlock()
	loop.done <- err
}
