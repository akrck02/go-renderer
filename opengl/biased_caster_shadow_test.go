package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// liftedCard is a lit opaque card six units over the floor's middle, pulled towards the camera by
// bias.
func liftedCard(bias float32) *scene.Node {
	card := &scene.Mesh{Positions: []float32{-2, 6, -2, -2, 6, 2, 2, 6, 2, 2, 6, -2},
		Normals: []float32{0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0}, Indices: []uint32{0, 1, 2, 0, 2, 3},
		Material: &scene.Material{BaseColor: graphics.Vector{0.5, 0.5, 0.5, 1}, DoubleSided: true, DepthBias: bias}}
	return &scene.Node{Name: "card", Mesh: card}
}

// A depth bias pulls a surface towards the camera so that it wins its depth test: where it is
// seen, and so where its shadow falls, stay as they are. The shadow pass draws casters with the
// scene's vertex shader, which applies the bias towards cameraPosition, but the depth-only
// programs are never given the camera's position: there it is (0, 0, 0), the world's origin, and
// a biased caster is pulled towards it, so its shadow shrinks and slides off where it belongs.
func TestADepthBiasLeavesACastersShadowWhereItFalls(test *testing.T) {
	test.Skip("hunter: the shadow pass pulls a biased caster towards the world's origin (round 210)")
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = true
	world, lens := nightGround()
	world.Environment.SunDirection = graphics.Vector{-0.5, 1, 0, 0}
	world.Environment.Ambient = 0.3
	const shadowX, shadowY = 52, 32 // beside the card on screen, where its shadow falls
	shadowAt := func(bias float32) [4]byte {
		world.Nodes = append(world.Nodes[:1], liftedCard(bias))
		renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
		return floorPixel(shadowX, shadowY)
	}
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	lit := floorPixel(shadowX, shadowY)
	unbiased := shadowAt(0)
	if unbiased == lit {
		test.Fatalf("the card casts no shadow at (%d, %d): %v", shadowX, shadowY, lit)
	}
	const bias = 0.3 // large, so a pull towards the wrong point moves the shadow many pixels
	if biased := shadowAt(bias); biased != unbiased {
		test.Errorf("with a bias of %v the floor shows %v where the card's shadow was %v (lit: %v)", bias, biased, unbiased, lit)
	}
}
