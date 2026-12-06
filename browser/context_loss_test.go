//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/input"
)

// Hunter q, round 94: a WebGL context the browser takes away (a phone that put the tab in the
// background, a GPU reset, too many contexts on the page) and gives back.

// A browser gives a lost context back only to a page that asked for it, by cancelling the
// webglcontextlost event; then it sends webglcontextrestored, after which every buffer, texture,
// program and vertex array object made before is gone and must be made again. Nothing in the
// package listens for either: the context is never given back, and the canvas stays blank until
// the page is reloaded. Nor does it tell the program, which made its renderer itself.
func TestALostWebGLContextIsAskedBack(test *testing.T) {
	test.Skip("hunter: nothing listens for webglcontextlost, so the browser never restores the context and the canvas stays blank until a reload (severity 2, pre-existing)")
	element := fakePage(test)
	element.Set("getContext", js.Global().Call("eval", "() => "+countingContext))
	canvas := &Canvas{element: element, changed: func() {}}
	canvas.Attach(input.NewState())
	test.Cleanup(canvas.Detach)
	if _, err := canvas.WebGL(true); err != nil {
		test.Fatal(err)
	}
	lost := js.Global().Call("eval", `({type: "webglcontextlost", defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }})`)
	listeners := js.Global().Get("pageListeners")
	for index := range listeners.Length() {
		if listener := listeners.Index(index); listener.Get("type").String() == "webglcontextlost" {
			listener.Get("handle").Invoke(lost)
		}
	}
	if !lost.Get("defaultPrevented").Bool() {
		test.Error("a lost context was not asked back: the browser will not restore it")
	}
}
