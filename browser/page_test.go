//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"
	"time"

	"github.com/akrck02/go-renderer/input"
	"github.com/akrck02/go-renderer/window"
)

// fakePage installs the little of a browser page the canvas and the loop use, under node: a
// document, a canvas element 400 × 300 CSS pixels, ResizeObserver, matchMedia,
// requestAnimationFrame and cancelAnimationFrame. Animation frames are kept, not run: a test
// delivers them, or, as a hidden tab does, never does. It returns the element. When the test
// ends, the page is taken away again: the globals are as they were before (none, under node), so
// a test that needs no page, or runs again with -count, finds none.
func fakePage(test *testing.T) js.Value {
	test.Helper()
	saved := js.Global().Call("eval", savePageGlobals)
	test.Cleanup(func() { restoreGlobals(saved) })
	js.Global().Call("eval", pageScript)
	return js.Global().Get("pageCanvas")
}

// savePageGlobals is the script that gives the globals pageScript sets, as pairs of a name and
// its property descriptor, for restoreGlobals to put back.
const savePageGlobals = `
		["pageListeners", "listening", "document", "addEventListener",
			"removeEventListener", "devicePixelRatio", "pageObservers", "ResizeObserver", "mediaQueries",
			"matchMedia", "pendingFrames", "lastFrameNumber", "requestAnimationFrame",
			"cancelAnimationFrame", "deliverFrames", "changeDensity", "pageCanvas", "location"
		].map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]);
	`

// pageScript is the page fakePage installs: its document, window listeners, density, location,
// ResizeObserver, matchMedia, the kept animation frames and the canvas element.
const pageScript = `
		globalThis.pageListeners = [];
		globalThis.listening = (name) => ({
			addEventListener(type, handle) { pageListeners.push({name, type, handle}); },
			removeEventListener(type, handle) {
				pageListeners = pageListeners.filter((l) => !(l.name === name && l.type === type && l.handle === handle));
			},
		});
		globalThis.document = Object.assign(listening("document"), {fullscreenElement: null,
			pointerLockElement: null, lockExits: 0, exitPointerLock() { this.lockExits++; },
			getElementById: (id) => (id === "page-canvas" ? pageCanvas : null), querySelector: () => pageCanvas});
		globalThis.addEventListener = listening("window").addEventListener;
		globalThis.removeEventListener = listening("window").removeEventListener;
		globalThis.devicePixelRatio = 1;
		globalThis.location = {reloads: 0, reload() { this.reloads++; }};
		globalThis.pageObservers = [];
		globalThis.ResizeObserver = class {
			constructor(callback) { this.callback = callback; this.options = {}; }
			observe(element, options) { this.options = options || {}; pageObservers.push(this); }
			disconnect() { pageObservers = pageObservers.filter((o) => o !== this); }
		};
		globalThis.mediaQueries = [];
		globalThis.matchMedia = (query) => {
			const list = {query, handlers: [], addEventListener(type, handle) { this.handlers.push(handle); },
				removeEventListener(type, handle) { this.handlers = this.handlers.filter((h) => h !== handle); }, addListener(handle) { this.handlers.push(handle); }, removeListener() {}};
			mediaQueries.push(list);
			return list;
		};
		globalThis.pendingFrames = [];
		globalThis.lastFrameNumber = 0;
		globalThis.requestAnimationFrame = (callback) => { pendingFrames.push({number: ++lastFrameNumber, callback}); return lastFrameNumber; };
		globalThis.cancelAnimationFrame = (number) => { pendingFrames = pendingFrames.filter((f) => f.number !== number); };
		globalThis.deliverFrames = () => { const due = pendingFrames; pendingFrames = []; due.forEach((f) => f.callback(0)); };
		// What a browser does when the screen's density changes (the window moved to another
		// screen, the page zoomed) and the canvas keeps its CSS size: media queries on the
		// resolution change, and only observers of the device-pixel box are called.
		globalThis.changeDensity = (density) => {
			globalThis.devicePixelRatio = density;
			mediaQueries.forEach((list) => list.handlers.forEach((handle) => handle({matches: false})));
			pageObservers.filter((o) => o.options.box === "device-pixel-content-box").forEach((o) => o.callback([], o));
		};
		globalThis.pageCanvas = Object.assign(listening("canvas"),
			{clientWidth: 400, clientHeight: 300, width: 0, height: 0, style: {}, setPointerCapture() {},
				focus() {}, lockRequests: 0, requestPointerLock() { this.lockRequests++; }});
	`

// restoreGlobals puts back the globals fakePage saved, as pairs of a name and its property
// descriptor, and deletes those that did not exist before.
func restoreGlobals(saved js.Value) {
	object, reflect := js.Global().Get("Object"), js.Global().Get("Reflect")
	for index := range saved.Length() {
		name, descriptor := saved.Index(index).Index(0), saved.Index(index).Index(1)
		if descriptor.IsUndefined() {
			reflect.Call("deleteProperty", js.Global(), name)
			continue
		}
		object.Call("defineProperty", js.Global(), name, descriptor)
	}
}

// A canvas keeps a drawing buffer of its CSS size times the screen's density. When the density
// changes and the CSS size does not (the window dragged to a denser screen, a canvas of a fixed
// CSS size and the page zoomed), a content-box ResizeObserver is not called, so the buffer keeps
// the old density: the frame is drawn at half the pixels and stretched, blurred.
func TestTheDrawingBufferFollowsTheScreensDensity(test *testing.T) {
	element := fakePage(test)
	canvas, state := &Canvas{element: element, changed: func() {}}, input.NewState()
	canvas.Attach(state)
	test.Cleanup(canvas.Detach)
	js.Global().Call("changeDensity", 2)
	if width := element.Get("width").Int(); width != 800 || state.FramebufferWidth != 800 {
		test.Errorf("at density 2 the buffer is %d wide and the input says %d; want 800", width, state.FramebufferWidth)
	}
	if state.WindowWidth != 400 {
		test.Errorf("the window is %d CSS pixels wide, want 400", state.WindowWidth)
	}
}

// Stop ends the loop "after one more frame, so that Run returns". A hidden tab gives no animation
// frames, so a Stop while the page is hidden never ends Run: the program cannot leave, and its
// listeners stay on the page (keys still reach a program that was told to stop).
func TestStopEndsTheLoopWhileThePageIsHidden(test *testing.T) {
	element := fakePage(test)
	canvas := &Canvas{element: element, changed: func() {}}
	app := &window.Application{Options: window.Options{DrawOnDemand: true}}
	returned := make(chan error, 1)
	go func() { returned <- Run(canvas, app, func() error { return nil }) }()
	waitForLoop(test)
	Stop()
	select {
	case <-returned:
	case <-time.After(time.Second):
		test.Fatal("Run had not returned a second after Stop, with the page hidden")
	}
}

// stepThatNeverComesDue is a fixed step, in seconds, longer than any test: a frame after the
// first finds its borrowed step still owed, however slowly a loaded machine delivers it.
const stepThatNeverComesDue = 3600

// With frames delivered, Stop ends Run after one more frame and takes every listener off the
// page; Wake and Stop after that do nothing.
func TestStopEndsTheLoopAndLeavesThePageAsItFoundIt(test *testing.T) {
	element := fakePage(test)
	canvas := &Canvas{element: element, changed: func() {}}
	app := &window.Application{Options: window.Options{DrawOnDemand: true, FixedStepSeconds: stepThatNeverComesDue}}
	frames := 0
	returned := make(chan error, 1)
	go func() { returned <- Run(canvas, app, func() error { frames++; return nil }) }()
	waitForLoop(test)
	js.Global().Call("deliverFrames")
	Stop()
	js.Global().Call("deliverFrames")
	select {
	case err := <-returned:
		if err != nil {
			test.Fatal(err)
		}
	case <-time.After(time.Second):
		test.Fatal("Run had not returned a second after Stop and a frame")
	}
	if left := js.Global().Get("pageListeners").Length(); left != 0 {
		test.Errorf("%d listeners are left on the page", left)
	}
	if observers := js.Global().Get("pageObservers").Length(); observers != 0 {
		test.Errorf("%d size observers are left on the page", observers)
	}
	Wake()
	Stop()
	if pending := js.Global().Get("pendingFrames").Length(); pending != 0 {
		test.Errorf("Wake and Stop after the loop ended asked for %d frames", pending)
	}
	if frames != 1 { // the one Stop asked for comes before the next step is due (an hour), and would repeat it
		test.Errorf("drew %d frames, want 1: the first, its step borrowed", frames)
	}
}

// waitForLoop waits until Run has started its loop.
func waitForLoop(test *testing.T) {
	test.Helper()
	for deadline := time.Now().Add(time.Second); currentLoop() == nil; {
		if time.Now().After(deadline) {
			test.Fatal("Run did not start its loop")
		}
		time.Sleep(time.Millisecond)
	}
}
