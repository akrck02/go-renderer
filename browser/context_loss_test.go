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
// program and vertex array object made before is gone and must be made again.
func TestALostWebGLContextIsAskedBack(test *testing.T) {
	webglOnFakePage(test)
	lost := js.Global().Call("eval", `({defaultPrevented: false, preventDefault() { this.defaultPrevented = true; }})`)
	sendToPage("webglcontextlost", lost)
	if !lost.Get("defaultPrevented").Bool() {
		test.Error("a lost context was not asked back: the browser will not restore it")
	}
}

// The program made its renderers itself, so only it can make them again: the page draws again
// once it has.
func TestARestoredWebGLContextRemakesTheRenderers(test *testing.T) {
	webgl := webglOnFakePage(test)
	webgl.CreateBuffer()
	remade := 0
	webgl.OnRestored(func() { remade++ })
	sendToPage("webglcontextrestored", js.Global().Get("Object").New())
	if remade != 1 {
		test.Errorf("the renderers were remade %d times after the context came back, want 1", remade)
	}
	if len(webgl.objects) != 0 {
		test.Errorf("%d objects of the lost context are still kept", len(webgl.objects))
	}
}

// A program that says nothing still comes back drawing: its page starts over.
func TestARestoredWebGLContextWithNothingToRemakeReloadsThePage(test *testing.T) {
	webglOnFakePage(test)
	sendToPage("webglcontextrestored", js.Global().Get("Object").New())
	if reloads := js.Global().Get("location").Get("reloads").Int(); reloads != 1 {
		test.Errorf("the page was reloaded %d times after the context came back, want 1", reloads)
	}
}

// webglOnFakePage opens WebGL on a fake page's canvas, over a context that draws nothing.
func webglOnFakePage(test *testing.T) *WebGL {
	test.Helper()
	element := fakePage(test)
	element.Set("getContext", js.Global().Call("eval", "() => "+countingContext))
	canvas := &Canvas{element: element, changed: func() {}}
	canvas.Attach(input.NewState())
	test.Cleanup(canvas.Detach)
	webgl, err := canvas.WebGL(true)
	if err != nil {
		test.Fatal(err)
	}
	return webgl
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
