//go:build js && wasm

// Package browser runs go-renderer programs in a web browser, built with GOOS=js GOARCH=wasm: a
// canvas stands in for the window, its DOM events become an input.State, WebGL2 draws through the
// gles renderers, and requestAnimationFrame drives the same fixed-step loop as the desktop, drawing
// only when something happens.
package browser

import (
	"math"
	"strconv"
	"syscall/js"

	"github.com/akrck02/go-renderer/failure"
	"github.com/akrck02/go-renderer/input"
)

// Canvas is the page's drawing surface and the source of its input. It fills its place in the
// page (its CSS size) and draws at the screen's density, so text stays sharp on high-density
// screens.
type Canvas struct {
	element  js.Value
	state    *input.State
	detaches []func() // each listener and observer the canvas added, taken off again
	cursor   input.CursorShape
	buttons  int // the mouse buttons held, as PointerEvent.buttons' bits
	// cursorLocked is the browser's pointer lock on the canvas, as its last pointerlockchange said
	cursorLocked    bool
	lockRefusalTold bool               // a refused lock was reported (CursorLockRefused), once
	lockAsked       bool               // a lock was asked of the browser, which has not answered yet
	fingers         input.TouchPointer // a phone's or a tablet's fingers, as the pointer and as touches
	// heldKeys are the keys held, by KeyboardEvent.code: what each was read as when pressed, so
	// its release lets go of the same key whatever it prints by then.
	heldKeys map[string]heldKey
	// readByCharacter are the places known to write a character of keysByCharacter without
	// Shift, by a press without it or by the layout (readLayout), as the desktop reads them
	// whether Shift is held or not.
	readByCharacter map[string]input.Key
	// writesOther are the places of placesKnownByCharacter known, by the layout or by a press
	// without Shift, to write neither + nor -: no key at all, as on the desktop.
	writesOther map[string]bool
	// changed is called after every event, so the loop can schedule a frame.
	changed func()
}

// OpenCanvas takes the page's canvas with this id (the first canvas when id is empty).
func OpenCanvas(id string) (*Canvas, error) {
	document := js.Global().Get("document")
	var element js.Value
	if id == "" {
		element = document.Call("querySelector", "canvas")
	} else {
		element = document.Call("getElementById", id)
	}
	if element.IsNull() || element.IsUndefined() {
		return nil, failure.Wrap(CanvasNotFound, id, nil)
	}
	// the canvas takes keyboard focus, and touches on it are the program's, not the page's scroll
	element.Set("tabIndex", 0)
	element.Get("style").Set("touchAction", "none")
	element.Get("style").Set("outline", "none")
	return &Canvas{element: element, changed: func() {}}, nil
}

// Attach makes the canvas fill an input.State from now on: pointer, wheel, keyboard, size and the
// layout of a pad that connects.
func (canvas *Canvas) Attach(state *input.State) {
	canvas.state = state
	state.Clipboard = &pageClipboard{}
	canvas.updateSize()
	canvas.listen(canvas.element, "pointermove", canvas.pointerMoved)
	canvas.listen(canvas.element, "pointerdown", canvas.pointerPressed)
	canvas.listen(canvas.element, "pointerup", canvas.pointerReleased)
	canvas.listen(canvas.element, "pointercancel", canvas.pointerCancelled)
	canvas.listen(canvas.element, "pointerleave", canvas.pointerLeft)
	canvas.listen(canvas.element, "wheel", canvas.wheelTurned)
	canvas.listen(canvas.element, "contextmenu", func(event js.Value) { event.Call("preventDefault") })
	canvas.listen(canvas.element, "keydown", canvas.keyPressed)
	canvas.listen(canvas.element, "keyup", canvas.keyReleased)
	canvas.listen(canvas.element, "blur", func(js.Value) { canvas.lostFocus() })
	canvas.listen(canvas.element, "focus", func(js.Value) { canvas.readLayout(nil) }) // the layout may have changed meanwhile
	canvas.readLayout(nil)
	canvas.listen(js.Global().Get("document"), "paste", canvas.pasted)
	canvas.listen(js.Global().Get("document"), "fullscreenchange", canvas.fullscreenChanged)
	canvas.listen(js.Global().Get("document"), "pointerlockchange", canvas.cursorLockChanged)
	canvas.listen(js.Global().Get("document"), "pointerlockerror", func(js.Value) {
		canvas.lockAsked = false
		canvas.cursorLockRefused()
	})
	canvas.listen(js.Global(), "gamepadconnected", canvas.padConnected)
	canvas.observeSize()
	canvas.watchDensity()
}

// listen adds an event listener that cannot be passive, so it may stop the page's own reaction
// (scrolling on a wheel turn, moving focus on Tab).
func (canvas *Canvas) listen(target js.Value, event string, handle func(event js.Value)) {
	function := js.FuncOf(func(_ js.Value, arguments []js.Value) any {
		handle(arguments[0])
		canvas.changed()
		return nil
	})
	options := map[string]any{"passive": false}
	target.Call("addEventListener", event, function, options)
	canvas.detaches = append(canvas.detaches, func() {
		target.Call("removeEventListener", event, function, options)
		function.Release()
	})
}

// Detach takes off what Attach added: a program that stops, while the page goes on, leaves no
// listener behind (the document's would call into a program that has exited).
func (canvas *Canvas) Detach() {
	if canvas.cursorLocked || canvas.lockAsked {
		js.Global().Get("document").Call("exitPointerLock")
	}
	if canvas.lockAsked {
		leaveLateLock(canvas.element)
	}
	for _, detach := range canvas.detaches {
		detach()
	}
	canvas.detaches = nil
}

// padConnected sets the pad's layout from the vendor in the name the browser gives it.
func (canvas *Canvas) padConnected(event js.Value) {
	canvas.state.Feed().SetPadLayout(input.PadLayoutFromName(event.Get("gamepad").Get("id").String()))
}

// isFinger tells a touch from a mouse or a pen: fingers can be several, and make gestures.
func isFinger(event js.Value) bool { return event.Get("pointerType").String() == "touch" }

// fingerOf is a pointer event's finger, with where it is in layout pixels.
func fingerOf(event js.Value) (int64, float32, float32) {
	return int64(event.Get("pointerId").Int()), float32(event.Get("offsetX").Float()), float32(event.Get("offsetY").Float())
}

func (canvas *Canvas) pointerMoved(event js.Value) {
	if isFinger(event) {
		finger, x, y := fingerOf(event)
		canvas.fingers.Move(canvas.state, finger, x, y, 1)
		return
	}
	if canvas.cursorLocked {
		canvas.lockedPointerMoved(event)
	} else {
		canvas.state.Feed().MoveCursor(event.Get("offsetX").Float(), event.Get("offsetY").Float())
	}
	if canvas.buttons != 0 { // only a press on the canvas starts a drag: not one from elsewhere
		canvas.followButtons(event.Get("buttons").Int())
	}
}

// followButtons presses and releases the mouse buttons whose bits (PointerEvent.buttons) changed. Pointer Events send
// pointerdown only for the first button down and pointerup only for the last one up: a button
// pressed or let go while another is held arrives as a pointermove, seen only in event.buttons.
func (canvas *Canvas) followButtons(held int) {
	for _, each := range mouseButtonBits {
		if held&each.bit != canvas.buttons&each.bit {
			canvas.state.Feed().SetButton(each.button, held&each.bit != 0)
		}
	}
	canvas.buttons = held
}

func (canvas *Canvas) pointerPressed(event js.Value) {
	canvas.element.Call("focus")
	canvas.applyFullscreen(true) // a press lets a page take the whole screen, and lock the pointer
	canvas.applyCursorLock(true)
	// keep receiving the pointer's events while it is held, even outside the canvas (a drag)
	canvas.element.Call("setPointerCapture", event.Get("pointerId"))
	event.Call("preventDefault")
	if isFinger(event) {
		finger, x, y := fingerOf(event)
		canvas.fingers.Begin(canvas.state, finger, x, y, 1)
		return
	}
	canvas.pointerMoved(event)
	canvas.followButtons(event.Get("buttons").Int())
}

func (canvas *Canvas) pointerReleased(event js.Value) {
	if isFinger(event) {
		finger, x, y := fingerOf(event)
		canvas.fingers.End(canvas.state, finger, x, y, 1)
		return
	}
	canvas.pointerMoved(event)
	canvas.followButtons(event.Get("buttons").Int())
}

// pointerLeft takes the mouse off the canvas when it leaves it, so what was under it is no longer
// hovered. A drag captures the pointer, and the browser sends this only once it ends; a finger's
// lifting is the TouchPointer's.
func (canvas *Canvas) pointerLeft(event js.Value) {
	if isFinger(event) || canvas.buttons != 0 {
		return
	}
	canvas.state.Feed().PointerLeaves()
}

// pointerCancelled lets everything go when the browser takes a gesture over (a pen's palm
// rejection, a pan the page scrolls): the person did not let go, so a held button ends without
// a click.
func (canvas *Canvas) pointerCancelled(event js.Value) {
	if isFinger(event) {
		canvas.fingers.Cancel(canvas.state)
		return
	}
	for _, each := range mouseButtonBits {
		if canvas.buttons&each.bit != 0 {
			canvas.state.Feed().CancelButton(each.button)
		}
	}
	canvas.buttons = 0
}

func (canvas *Canvas) wheelTurned(event js.Value) {
	mode := event.Get("deltaMode").Int()
	canvas.state.Feed().AddScroll(wheelLines(event.Get("deltaY").Float(), mode))
	canvas.state.Feed().AddHorizontalScroll(wheelLines(event.Get("deltaX").Float(), mode))
	event.Call("preventDefault")
}

func (canvas *Canvas) keyPressed(event js.Value) {
	canvas.applyFullscreen(true) // a key lets a page take the whole screen, and lock the pointer
	canvas.applyCursorLock(true)
	shortcut := input.IsShortcut(event.Get("ctrlKey").Bool(), event.Get("altKey").Bool(), event.Get("metaKey").Bool())
	code := event.Get("code").String()
	modified := event.Get("altKey").Truthy() || event.Get("ctrlKey").Truthy() || event.Get("metaKey").Truthy()
	if key, known := canvas.readKey(code, event.Get("key").String(), event.Get("shiftKey").Truthy(), modified); known {
		if event.Get("repeat").Bool() {
			canvas.state.Feed().RepeatKey(key)
		} else {
			canvas.state.Feed().SetKey(key, true)
			canvas.holdKey(code, heldKey{key: key, duringCommand: event.Get("metaKey").Bool()})
		}
	}
	if character, typed := typedCharacter(event.Get("key").String(), shortcut); typed {
		canvas.state.Feed().AddCharacter(character)
	}
	if !keepsDefault(event, shortcut) {
		event.Call("preventDefault")
	}
}

// keepsDefault tells whether the browser should still act on a key: copy, cut and paste, so the
// paste event brings the system clipboard's text, and reloading the page.
func keepsDefault(event js.Value, shortcut bool) bool {
	if !shortcut {
		return false
	}
	switch event.Get("code").String() {
	case "KeyC", "KeyX", "KeyV", "KeyR":
		return true
	}
	return false
}

// keyReleased lets go of the key pressed at the event's place. When the last Command is let go,
// it also lets go of the keys pressed while it was held: on a Mac, browsers send no keyup for
// a key let go while Command is down, so those keys would stay held until the page lost the focus.
func (canvas *Canvas) keyReleased(event js.Value) {
	canvas.releaseKey(event.Get("code").String())
	if event.Get("metaKey").Bool() {
		return // a Command is still held: the keys pressed with it may still be down
	}
	for code, held := range canvas.heldKeys {
		if held.duringCommand {
			canvas.releaseKey(code)
		}
	}
}

// readKey is the input key a press stands for (keyOf), Shift held either by the event's word or
// by a Shift key the canvas holds. A place read by its character without Shift is read so with
// Shift too, as on the desktop: the Spanish + key stays KeyPlus when Shift makes it write "*".
// A US = or - place seen writing something else with no modifier is no key
// (placesKnownByCharacter). Only a press with no modifier at all (modified: Alt or Option,
// Control or Command held) teaches what a place writes: on a Mac, Option with = writes "≠".
func (canvas *Canvas) readKey(code, key string, shiftKey, modified bool) (input.Key, bool) {
	if shiftKey || canvas.holds(input.KeyShift) {
		return canvas.readPlace(code, key)
	}
	mapped, known := keyOf(code, key, false)
	if _, byCharacter := keysByCharacter[key]; known && byCharacter {
		if !modified {
			canvas.rememberReading(code, mapped)
			delete(canvas.writesOther, code)
		}
		return mapped, true
	}
	if modified {
		return canvas.readPlace(code, key)
	}
	if placesKnownByCharacter[code] {
		canvas.rememberWritingOther(code)
		return input.KeyUnknown, false
	}
	return mapped, known
}

// readPlace is the input key a press stands for when what it writes is not what its place writes
// alone (Shift or another modifier is held): what the place was read as with no modifier, by a
// press or by the layout, or else what keyOf makes of it.
func (canvas *Canvas) readPlace(code, key string) (input.Key, bool) {
	if canvas.writesOther[code] {
		return input.KeyUnknown, false
	}
	if remembered, found := canvas.readByCharacter[code]; found {
		return remembered, true
	}
	return keyOf(code, key, true)
}

// rememberReading remembers that a place writes, without Shift, the character of this key.
func (canvas *Canvas) rememberReading(code string, key input.Key) {
	if canvas.readByCharacter == nil {
		canvas.readByCharacter = map[string]input.Key{}
	}
	canvas.readByCharacter[code] = key
}

// holds tells whether some key the canvas holds was read as this input key.
func (canvas *Canvas) holds(key input.Key) bool {
	for _, held := range canvas.heldKeys {
		if held.key == key {
			return true
		}
	}
	return false
}

// heldKey is a key held: the input key it was read as, and whether Command was held as it was pressed.
type heldKey struct {
	key           input.Key
	duringCommand bool
}

// holdKey remembers a key pressed at a place, for its release.
func (canvas *Canvas) holdKey(code string, held heldKey) {
	if canvas.heldKeys == nil {
		canvas.heldKeys = map[string]heldKey{}
	}
	canvas.heldKeys[code] = held
}

// releaseKey lets go of the key held at a place, as it was read when pressed.
func (canvas *Canvas) releaseKey(code string) {
	held, found := canvas.heldKeys[code]
	if !found {
		return
	}
	delete(canvas.heldKeys, code)
	if canvas.holds(held.key) {
		return // another place stands for the same key (the other Shift) and is still down
	}
	canvas.state.Feed().SetKey(held.key, false)
}

// lostFocus lets go of everything held when the canvas loses the focus: the releases and the
// fingers' lifts would never arrive, so a camera would keep turning, and the next touch would
// count as a second finger and never become the pointer.
func (canvas *Canvas) lostFocus() {
	canvas.state.Feed().ReleaseEverything()
	clear(canvas.heldKeys)
	canvas.buttons = 0 // released above
	canvas.fingers.Cancel(canvas.state)
}

func (canvas *Canvas) pasted(event js.Value) {
	text := event.Get("clipboardData").Call("getData", "text")
	if clipboard, ok := canvas.state.Clipboard.(*pageClipboard); ok {
		clipboard.text = text.String()
	}
}

// observeSize keeps the drawing buffer the canvas's size on screen times the screen's density.
func (canvas *Canvas) observeSize() {
	resized := js.FuncOf(func(js.Value, []js.Value) any {
		canvas.updateSize()
		canvas.changed()
		return nil
	})
	observer := js.Global().Get("ResizeObserver").New(resized)
	observer.Call("observe", canvas.element)
	canvas.detaches = append(canvas.detaches, func() {
		observer.Call("disconnect")
		resized.Release()
	})
}

// watchDensity keeps the drawing buffer at the screen's density when only the density changes (the
// window dragged to a denser screen, a canvas of a fixed CSS size and the page zoomed): the
// ResizeObserver is not called then. A media query matches the density of the moment, so each
// change asks a new one for the next.
func (canvas *Canvas) watchDensity() {
	var query js.Value
	var densityChanged js.Func
	watch := func() {
		density := js.Global().Get("devicePixelRatio").Float()
		query = js.Global().Call("matchMedia", "(resolution: "+strconv.FormatFloat(density, 'g', -1, 64)+"dppx)")
		query.Call("addEventListener", "change", densityChanged)
	}
	densityChanged = js.FuncOf(func(js.Value, []js.Value) any {
		query.Call("removeEventListener", "change", densityChanged)
		watch()
		canvas.updateSize()
		canvas.changed()
		return nil
	})
	watch()
	canvas.detaches = append(canvas.detaches, func() {
		query.Call("removeEventListener", "change", densityChanged)
		densityChanged.Release()
	})
}

// screenDensity is the page's devicePixelRatio: device pixels per CSS pixel. One that is not a
// finite positive number (a browser or a test that sets it so) counts as 1: multiplied as it is,
// 0 or NaN made the buffer 0 wide, and Inf made it 9.2e18 wide.
func screenDensity() float64 {
	density := js.Global().Get("devicePixelRatio").Float()
	if !(density > 0) || math.IsInf(density, 1) {
		return 1
	}
	return density
}

// updateSize sets the canvas's buffer to its size on screen in device pixels and tells the input:
// the cursor is in CSS pixels (the window size), the frame in device pixels (the framebuffer).
func (canvas *Canvas) updateSize() {
	density := screenDensity()
	width := canvas.element.Get("clientWidth").Int()
	height := canvas.element.Get("clientHeight").Int()
	framebufferWidth := int(math.Round(float64(width) * density))
	framebufferHeight := int(math.Round(float64(height) * density))
	if canvas.element.Get("width").Int() != framebufferWidth || canvas.element.Get("height").Int() != framebufferHeight {
		canvas.element.Set("width", framebufferWidth)
		canvas.element.Set("height", framebufferHeight)
	}
	canvas.state.WindowWidth, canvas.state.WindowHeight = width, height
	canvas.state.FramebufferWidth, canvas.state.FramebufferHeight = framebufferWidth, framebufferHeight
}

// applyCursor shows the pointer shape the program asked for.
func (canvas *Canvas) applyCursor() {
	shape := canvas.state.CursorShape()
	if shape == canvas.cursor {
		return
	}
	canvas.cursor = shape
	canvas.element.Get("style").Set("cursor", cursorStyles[shape])
}

// applyFullscreen puts the canvas on the whole screen when the program asks, or takes it off. A
// browser lets a page take the whole screen only while it answers a key or a click, so the
// program's request waits for the next one (answering is true then); leaving it needs no such
// moment.
func (canvas *Canvas) applyFullscreen(answering bool) {
	document := js.Global().Get("document")
	shown := document.Get("fullscreenElement")
	on := !shown.IsNull() && !shown.IsUndefined()
	wanted := canvas.state.Fullscreen()
	if wanted == on || wanted && (!answering || !canvas.element.Get("requestFullscreen").Truthy()) {
		return
	}
	if wanted {
		canvas.element.Call("requestFullscreen")
		return
	}
	document.Call("exitFullscreen")
}

// fullscreenChanged follows the person leaving the whole screen themselves (Escape): the program
// no longer asks for it.
func (canvas *Canvas) fullscreenChanged(js.Value) {
	shown := js.Global().Get("document").Get("fullscreenElement")
	if shown.IsNull() || shown.IsUndefined() {
		canvas.state.SetFullscreen(false)
	}
}

// pageClipboard keeps copied text for the page. Copying also offers it to the system clipboard;
// reading the system's needs a permission, so pasting takes the text the browser's paste event
// brings (Control or Command and V).
type pageClipboard struct{ text string }

func (clipboard *pageClipboard) ClipboardText() string { return clipboard.text }

func (clipboard *pageClipboard) SetClipboardText(text string) {
	clipboard.text = text
	system := js.Global().Get("navigator").Get("clipboard")
	if system.IsUndefined() {
		return
	}
	system.Call("writeText", text) // a promise; failing (no permission) leaves the page's copy
}

// rememberWritingOther remembers that a place of placesKnownByCharacter writes neither + nor -.
func (canvas *Canvas) rememberWritingOther(code string) {
	if canvas.writesOther == nil {
		canvas.writesOther = map[string]bool{}
	}
	canvas.writesOther[code] = true
}
