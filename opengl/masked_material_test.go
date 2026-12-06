package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/gles"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// maskedCard is a red square card over the floor's middle, cut under an opacity of 0.5, as glTF's
// alphaMode MASK cuts a leaf or a fence: its own opacity is opacity.
func maskedCard(opacity float32) *scene.Node {
	card := &scene.Mesh{Positions: []float32{-2, 1, -2, -2, 1, 2, 2, 1, 2, 2, 1, -2},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3},
		Material: &scene.Material{Kind: scene.UnlitKind, BaseColor: graphics.Vector{1, 0, 0, opacity}, AlphaCutoff: 0.5}}
	return &scene.Node{Name: "card", Mesh: card}
}

// A masked card is not drawn where its opacity is under its cutoff, and drawn opaque where it is
// over it, by both renderers that draw on a desktop: opengl's own, and gles's on the desktop's
// functions (as it draws in a browser and on Android).
func TestAMaskedCardIsCutWhereItsOpacityIsUnderItsCutoff(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	desktop, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	desktop.Shadows.Enabled = false
	portable, err := gles.NewSceneRenderer(newDesktopFunctions(), overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	for _, renderer := range []struct {
		name string
		draw func(*scene.Scene, camera.Lens)
	}{
		{"opengl", func(world *scene.Scene, lens camera.Lens) { desktop.Draw(world, lens, lightTestSide, lightTestSide, 0) }},
		{"gles", func(world *scene.Scene, lens camera.Lens) { portable.Draw(world, lens, lightTestSide, lightTestSide) }},
	} {
		world, lens := nightGround()
		renderer.draw(world, lens)
		floor := middlePixel()
		world.Nodes = append(world.Nodes, maskedCard(0.2))
		renderer.draw(world, lens)
		if cut := middlePixel(); cut != floor {
			test.Errorf("%s: a card at 0.2 cut under 0.5 shows %v over the floor's %v", renderer.name, cut, floor)
		}
		world.Nodes[1] = maskedCard(0.8)
		renderer.draw(world, lens)
		if shown := middlePixel(); shown[0] <= floor[0] || shown[1] != 0 || shown[3] != 255 {
			test.Errorf("%s: a card at 0.8 cut under 0.5 shows %v over the floor's %v; want it opaque red", renderer.name, shown, floor)
		}
	}
}
