package sceneplan

import (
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
	test.Skip("hunter: the seabed region is fitted with scene.Bounds, which counts instances by their origin only: an instanced ground tile's far edges (and a lone instance's whole tile) fall outside the seabed map, so the water there has no depth (severity 2)")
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
