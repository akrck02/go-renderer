package sceneplan

import (
	"math"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// insideRegion says whether a world point falls inside the seabed map's view volume.
func insideRegion(region SeabedRegion, point graphics.Vector) bool {
	clip := region.ViewProjection.Apply(point)
	for axis := range 3 {
		if !(clip[axis] >= -clip[3] && clip[axis] <= clip[3]) {
			return false
		}
	}
	return true
}

func TestTheSeabedMapCoversTheWholeOfAnInstancedGroundTile(test *testing.T) {
	const halfSide = 5
	tile := cube(2 * halfSide)
	tile.Material = &scene.Material{Kind: scene.LitKind, BaseColor: graphics.Vector{1, 1, 1, 1}}
	instances := &scene.Instances{Transforms: []graphics.Matrix{
		graphics.Translate(graphics.Vector{0, 0, -20, 0}),
		graphics.Translate(graphics.Vector{20, 0, -20, 0}),
	}}
	world := scene.New()
	world.Environment.Water = &scene.Water{Size: 100}
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: tile, Instances: instances}}
	plan := NewPlanner(MergingStore{}).Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).Seabed
	farCorner := graphics.Vector{20 + halfSide - 0.5, 0, -20, 1}
	if !insideRegion(plan.Region, farCorner) {
		test.Fatalf("the tile's far side %v is outside the seabed map %+v", farCorner, plan.Region)
	}
}

func TestTheSeabedMapCoversARotatedAndAScaledInstance(test *testing.T) {
	const halfSide, scale = 5, 3
	tile := cube(2 * halfSide)
	tile.Material = &scene.Material{Kind: scene.LitKind, BaseColor: graphics.Vector{1, 1, 1, 1}}
	rotated := graphics.Translate(graphics.Vector{0, 0, -20, 0}).Multiply(graphics.RotateY(math.Pi / 4))
	scaled := graphics.Translate(graphics.Vector{40, 0, -20, 0}).Multiply(graphics.Scale(graphics.Vector{scale, scale, scale, 1}))
	world := scene.New()
	world.Environment.Water = &scene.Water{Size: 100}
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: tile, Instances: &scene.Instances{Transforms: []graphics.Matrix{rotated, scaled}}}}
	plan := NewPlanner(MergingStore{}).Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{}).Seabed
	rotatedCorner := rotated.Apply(graphics.Vector{halfSide, halfSide, halfSide, 1}) // reaches x = -halfSide·√2
	scaledCorner := scaled.Apply(graphics.Vector{halfSide, -halfSide, halfSide, 1})  // x = 55, y = -15
	for _, corner := range []graphics.Vector{rotatedCorner, scaledCorner} {
		inner := graphics.Vector{corner[0] * 0.999, corner[1] * 0.999, corner[2], 1}
		if !insideRegion(plan.Region, inner) {
			test.Fatalf("the corner %v is outside the seabed map %+v", corner, plan.Region)
		}
	}
}
