package gles

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// overlayWithEverything is a drawing that makes the overlay pass build all it can: text, a
// picture, a blurred backdrop.
func overlayWithEverything() *draw2d.List {
	list := &draw2d.List{}
	panel := draw2d.Rectangle{X: 20, Y: 20, Width: 200, Height: 100}
	list.Backdrop(panel, 12, 24)
	list.Rectangle(panel, 12, draw2d.MustHex("#ffffff20"), draw2d.Transparent, 0)
	list.Text("harbour", 30, 60, 16, draw2d.Regular, draw2d.MustHex("#ffffff"))
	return list
}

// A released renderer leaves nothing it made on the context: no program, texture, buffer or
// framebuffer, whatever its frames needed (a textured mesh, text, a blurred backdrop).
func TestAReleasedRendererLeavesNothingOnTheContext(test *testing.T) {
	counter := newGPUCounter()
	renderer, err := NewSceneRenderer(counter, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	material := &scene.Material{Texture: &scene.Texture{Picture: draw2d.NewBlankImage(16, 16)}}
	world := scene.New()
	world.Nodes = []*scene.Node{triangle(material, []float32{0, 0, 1, 0, 0, 1})}
	world.Overlay.Drawing = overlayWithEverything()
	_, _, lens := newTexturedScene(test)
	renderer.Draw(world, lens, 640, 480)
	renderer.Release()
	flat, err := NewFlatRenderer(counter, overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	flat.Draw(overlayWithEverything(), draw2d.MustHex("#202020"), 640, 480, 1)
	flat.Release()
	if counter.made["framebuffer"] == 0 {
		test.Fatal("no frame blurred a backdrop: the test does not reach the blur")
	}
	for _, kind := range []string{"program", "texture", "buffer", "framebuffer"} {
		if live := counter.live(kind); live != 0 {
			test.Errorf("after Release the context holds %d of %d %ss made", live, counter.made[kind], kind)
		}
	}
}
