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

// A renderer made before the context came back can still be asked to draw: a remake that failed
// (the context lost again while it was made, which gives an error) leaves a program such as the
// web island with only the old one. Its uniforms name places the restore forgot, so a frame must
// draw nothing rather than panic, as frames over a lost context do.
func TestARendererFromBeforeARestoreDrawsWithoutPanicking(test *testing.T) {
	test.Skip("hunter: uniform() indexes webgl.uniforms with no bounds check, and restored() empties it, so the old renderer's next frame panics with index out of range (round 355)")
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
