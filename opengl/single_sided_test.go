package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/camera"
	"github.com/akrck02/go-renderer/gles"
	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// cardFacingDown is a red unlit card over the floor's middle whose front faces the ground: seen
// from the camera above, it shows its back.
func cardFacingDown(doubleSided bool) *scene.Node {
	card := &scene.Mesh{Positions: []float32{-2, 1, -2, -2, 1, 2, 2, 1, 2, 2, 1, -2},
		Normals: []float32{0, -1, 0, 0, -1, 0, 0, -1, 0, 0, -1, 0}, Indices: []uint32{0, 2, 1, 0, 3, 2},
		Material: &scene.Material{Kind: scene.UnlitKind, BaseColor: graphics.Vector{1, 0, 0, 1}, DoubleSided: doubleSided}}
	return &scene.Node{Name: "card", Mesh: card}
}

// Material.DoubleSided is glTF's doubleSided, which the loader copies: false asks that a surface's
// back is not drawn (back-face culling, in glTF's words). No renderer reads it (opengl, gles, metal
// and the 3DS draw every back), so a single-sided card seen from behind still covers what is
// beyond it, and the field promises what nothing does. Both renderers that draw on a desktop leave
// out the back of a single-sided card, and draw that of a double-sided one.
func TestASingleSidedCardSeenFromBehindIsNotDrawn(test *testing.T) {
	test.Skip("hunter: no renderer reads Material.DoubleSided; every back is drawn (round 205)")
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
		world.Nodes = append(world.Nodes, cardFacingDown(false))
		renderer.draw(world, lens)
		if shown := middlePixel(); shown != floor {
			test.Errorf("%s: the back of a single-sided card shows %v over the floor's %v", renderer.name, shown, floor)
		}
		world.Nodes[1] = cardFacingDown(true)
		renderer.draw(world, lens)
		if shown := middlePixel(); shown == floor {
			test.Errorf("%s: the back of a double-sided card is not drawn", renderer.name)
		}
	}
}
