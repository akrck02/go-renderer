package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// TestALampLightsTheGroundAroundIt draws a floor at night with a lamp over its middle: the middle
// is much brighter than without the lamp, and a corner out of its reach is as dark.
func TestALampLightsTheGroundAroundIt(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = false
	world, camera := nightGround()
	renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	darkMiddle, darkCorner := redAt(lightTestSide/2, lightTestSide/2), redAt(2, 2)
	world.Lights = []scene.PointLight{{Position: graphics.Vector{0, 1, 0, 1}, Color: graphics.Vector{1, 0.9, 0.7, 1.5}, Inner: 1, Outer: 4}}
	renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	litMiddle, litCorner := redAt(lightTestSide/2, lightTestSide/2), redAt(2, 2)
	if litMiddle < darkMiddle+60 {
		test.Errorf("the middle went from %d to %d under the lamp; wanted it much brighter", darkMiddle, litMiddle)
	}
	if difference := int(litCorner) - int(darkCorner); difference > 2 || difference < -2 {
		test.Errorf("a corner out of reach went from %d to %d", darkCorner, litCorner)
	}
}
