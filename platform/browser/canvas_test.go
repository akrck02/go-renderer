//go:build js && wasm

package browser

import (
	"errors"
	"syscall/js"
	"testing"
)

func TestAPageWithoutTheCanvasIsCanvasNotFound(test *testing.T) {
	fakePage(test)
	if _, err := OpenCanvas("no-such-canvas"); !errors.Is(err, CanvasNotFound) {
		test.Fatalf("%v, not %s", err, CanvasNotFound.Name())
	}
}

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

// sendToPage calls every listener of the fake page for this type of event with it.
func sendToPage(eventType string, event js.Value) {
	listeners := js.Global().Get("pageListeners")
	for index := range listeners.Length() {
		if listener := listeners.Index(index); listener.Get("type").String() == eventType {
			listener.Get("handle").Invoke(event)
		}
	}
}

// listenersOf is the handlers the fake page keeps for one event of one target.
func listenersOf(target, event string) []js.Value {
	var found []js.Value
	listeners := js.Global().Get("pageListeners")
	for index := range listeners.Length() {
		listener := listeners.Index(index)
		if listener.Get("name").String() == target && listener.Get("type").String() == event {
			found = append(found, listener.Get("handle"))
		}
	}
	return found
}
