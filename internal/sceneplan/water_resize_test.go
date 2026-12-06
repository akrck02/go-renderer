package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
	"github.com/akrck02/go-renderer/viewpoint"
)

// floorHalfWidth is how far the planned floor under the water reaches from its middle along x.
func floorHalfWidth(test *testing.T, frame Frame) float32 {
	test.Helper()
	for _, command := range frame.Commands {
		if command.Node == nil || command.Node.Name != "water floor" {
			continue
		}
		var reach float32
		positions := command.Node.Mesh.Positions
		for index := 0; index < len(positions); index += 3 {
			reach = max(reach, positions[index])
		}
		return reach
	}
	test.Fatal("the frame has no water floor")
	return 0
}

// The dark floor under a resized sea follows it: left at the first size, a grown sea would show
// the sky through its translucent surface past the old floor's edge. Once resized, the next frames
// of the same sea make nothing new.
func TestTheFloorUnderAResizedSeaFollowsItAndThenAllocatesNothing(test *testing.T) {
	world := scene.New()
	world.Environment.Water = &scene.Water{Level: 0, Size: 100}
	lens := viewpoint.Lens{Position: graphics.Vector{0, 10, 10, 1}, Up: graphics.Vector{0, 1, 0, 0}, Near: 0.1, Far: 2000}
	planner := NewPlanner(MergingStore{})
	planner.Plan(world, lens, 640, 480, ShadowSettings{})
	world.Environment.Water.Size = 1000
	if reach := floorHalfWidth(test, planner.Plan(world, lens, 640, 480, ShadowSettings{})); reach != 500 {
		test.Errorf("the floor under a sea 1000 across reaches %v from its middle, want 500", reach)
	}
	allocations := testing.AllocsPerRun(10, func() { planner.Plan(world, lens, 640, 480, ShadowSettings{}) })
	if allocations != 0 {
		test.Errorf("a frame of a sea already resized allocates %v times", allocations)
	}
}
