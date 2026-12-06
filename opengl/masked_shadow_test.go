package opengl

import (
	"testing"

	"github.com/go-gl/gl/v4.1-core/gl"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 75: the shadow of a masked card.

// floorPixel reads the pixel at (x, y), counted from the bottom-left as OpenGL does.
func floorPixel(x, y int) [4]byte {
	var pixel [4]byte
	gl.ReadPixels(int32(x), int32(y), 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, gl.Ptr(&pixel[0]))
	return pixel
}

// A masked card casts the shadow of what is drawn of it: a lit card six units over the floor,
// whose whole picture is under its cutoff, draws nothing and casts nothing on the floor beside it,
// where a low sun throws its shadow. The shadow pass writes the card's depth with no cut
// (depthOnlyFragmentShader), so a cut card still casts its whole square, as a leaf card would.
func TestAMaskedCardCutAwayCastsNoShadow(test *testing.T) {
	test.Skip("hunter: a masked card casts the shadow of its whole quad, cut parts too: the shadow pass does not cut (severity 2, pre-existing; a779d51 cuts the card but not its shadow)")
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = true
	world, lens := nightGround()
	world.Environment.SunDirection = graphics.Vector{-0.5, 1, 0, 0}
	world.Environment.Ambient = 0.3
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	const shadowX, shadowY = 52, 32 // where an opaque card's shadow falls
	floor := floorPixel(shadowX, shadowY)
	card := maskedCard(0.2)
	card.Mesh.Material.Kind = scene.LitKind
	card.Mesh.Positions = []float32{-2, 6, -2, -2, 6, 2, 2, 6, 2, 2, 6, -2}
	world.Nodes = append(world.Nodes, card)
	renderer.Draw(world, lens, lightTestSide, lightTestSide, 0)
	if under := floorPixel(shadowX, shadowY); under != floor {
		test.Errorf("beside a card cut away entirely the floor shows %v, without the card %v", under, floor)
	}
}
