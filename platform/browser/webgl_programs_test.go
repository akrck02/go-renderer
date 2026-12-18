//go:build js && wasm

package browser

import (
	"syscall/js"
	"testing"

	"github.com/akrck02/go-renderer/backend/gles"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/overlay"
	"github.com/akrck02/go-renderer/scene/sample"
	"github.com/akrck02/go-renderer/viewpoint"
)

// A uniform place from before a restore must never name one of the new context: it is null, which
// WebGL ignores, and the places the remade renderers ask for come after it, so an old renderer
// still drawing sets nothing of theirs.
func TestAUniformPlaceFromBeforeARestoreNamesNothingAfterIt(test *testing.T) {
	webgl := webglOver(js.Global().Call("eval", losableContext))
	webgl.uniforms = []js.Value{js.Global().Get("Object").New()}
	webgl.remake = func() {}
	webgl.restored()
	if !webgl.uniform(0).IsNull() {
		test.Error("the place from before the restore still names a location")
	}
	if len(webgl.uniforms) != 1 {
		test.Errorf("the restore left %d places, want the old one kept so new ones come after it", len(webgl.uniforms))
	}
}

// A renderer made before the context came back can still be asked to draw: a remake that failed
// (the context lost again while it was made, which gives an error) leaves a program such as the
// web island with only the old one. Its uniforms name places the restore forgot, so a frame must
// draw nothing rather than panic, as frames over a lost context do.
func TestARendererFromBeforeARestoreDrawsWithoutPanicking(test *testing.T) {
	webgl := webglOver(js.Global().Call("eval", losableContext))
	renderer, err := gles.NewSceneRenderer(webgl, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	world := sample.Island()
	lens := viewpoint.Lens{Position: graphics.Vector{0, 600, 900, 1}, Target: graphics.Vector{0, 0, 0, 1},
		Up: graphics.Vector{0, 1, 0, 0}, Far: 20000}
	renderer.Draw(world, lens, 640, 480)
	webgl.remake = func() {} // a remake whose new renderer failed, keeping none
	webgl.restored()
	if panicked := caught(func() { renderer.Draw(world, lens, 640, 480) }); panicked != nil {
		test.Errorf("the old renderer's frame after the restore panicked: %v", panicked)
	}
}
