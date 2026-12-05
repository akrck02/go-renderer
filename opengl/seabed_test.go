package opengl

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/opengl/overlay"
	"github.com/akrck02/go-renderer/scene"
)

// TestInstancesMovedIntoViewOverWaterAreDrawn moves the one instance of a floor tile from far
// away to under the camera, in a scene with water: drawing the seabed map must not use up the
// change, which the main pass needs to see the tile where it now is.
func TestInstancesMovedIntoViewOverWaterAreDrawn(test *testing.T) {
	openTestContext(test, lightTestSide, lightTestSide)
	renderer, err := NewSceneRenderer(overlay.Fonts{})
	if err != nil {
		test.Fatal(err)
	}
	renderer.Shadows.Enabled = false
	world, camera := nightGround()
	world.Environment.Water = &scene.Water{Level: -1, Size: 100}
	tile := world.Nodes[0]
	tile.Instances = &scene.Instances{Transforms: []graphics.Matrix{graphics.Translate(graphics.Vector{500, 0, 0, 0})}}
	renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	if drawn := renderer.Statistics.Instances; drawn != 0 {
		test.Fatalf("the tile far away drew %d instances, wanted none", drawn)
	}
	tile.Instances.Transforms[0] = graphics.Identity()
	tile.Instances.Dirty = true
	renderer.Draw(world, camera, lightTestSide, lightTestSide, 0)
	if drawn := renderer.Statistics.Instances; drawn != 1 {
		test.Fatalf("the tile moved under the camera drew %d instances, wanted 1", drawn)
	}
}
