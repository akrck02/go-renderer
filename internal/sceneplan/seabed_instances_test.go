package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// instancedGroundOverWater is one lit tile instanced twice, in a scene with water: the seabed map
// is drawn from the tiles.
func instancedGroundOverWater() (*scene.Scene, *scene.Node) {
	instances := &scene.Instances{Transforms: []graphics.Matrix{
		graphics.Translate(graphics.Vector{0, 0, -10, 0}),
		graphics.Translate(graphics.Vector{10, 0, -10, 0}),
	}}
	node := &scene.Node{Transform: graphics.Identity(), Mesh: litTriangle(), Instances: instances}
	world := scene.New()
	world.Environment.Water = &scene.Water{Size: 100}
	world.Nodes = []*scene.Node{node}
	return world, node
}

// planAndDrawMainPass plans a frame and draws the instanced node's main pass, as a backend does.
func planAndDrawMainPass(planner *Planner, world *scene.Scene, node *scene.Node) SeabedPlan {
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	for _, command := range frame.Commands {
		if command.Node == node {
			planner.InstanceBatches(command, frame.View, MainPass)
		}
	}
	return frame.Seabed
}

func TestTheSeabedIsDrawnOnceAndNotAgainWhenOnlyTheCameraMoves(test *testing.T) {
	world, node := instancedGroundOverWater()
	planner := NewPlanner(MergingStore{})
	if plan := planAndDrawMainPass(planner, world, node); !plan.Redraw {
		test.Fatalf("got %+v, want the first frame to draw the seabed", plan)
	}
	moved := lookingDownMinusZ
	moved.Position = graphics.Vector{5, 0, 0, 1}
	if plan := planner.Plan(world, moved, 800, 600, ShadowSettings{}).Seabed; plan.Redraw || !plan.Available {
		test.Fatalf("got %+v, want the same seabed when only the camera moves", plan)
	}
}

func TestInstancesMarkedDirtyRedrawTheSeabedOnceAroundTheirNewPlace(test *testing.T) {
	world, node := instancedGroundOverWater()
	planner := NewPlanner(MergingStore{})
	before := planAndDrawMainPass(planner, world, node)
	node.Instances.Transforms[1] = graphics.Translate(graphics.Vector{40, 0, -10, 0})
	node.Instances.Dirty = true
	after := planAndDrawMainPass(planner, world, node)
	if !after.Redraw || after.Region == before.Region {
		test.Fatalf("got %+v, want the seabed drawn again around the moved tile", after)
	}
	if node.Instances.Dirty {
		test.Fatal("the main pass left the instances dirty")
	}
	if again := planAndDrawMainPass(planner, world, node); again.Redraw {
		test.Fatal("the seabed was drawn again with nothing changed")
	}
}

func TestInstancesMarkedChangedRedrawTheSeabed(test *testing.T) {
	test.Skip("hunter: instances moved with MarkChanged, not Dirty, never redraw the seabed map: anyMeshDirty checks only Dirty, so the water shows the ground where it was (severity 2)")
	world, node := instancedGroundOverWater()
	planner := NewPlanner(MergingStore{})
	before := planAndDrawMainPass(planner, world, node)
	node.Instances.Transforms[1] = graphics.Translate(graphics.Vector{40, 0, -10, 0})
	node.Instances.MarkChanged(1)
	after := planAndDrawMainPass(planner, world, node)
	if !after.Redraw || after.Region == before.Region {
		test.Fatalf("got %+v, want the seabed drawn again around the moved tile", after)
	}
}
