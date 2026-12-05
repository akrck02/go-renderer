package sceneplan

import (
	"runtime"
	"testing"
	"weak"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// A program that makes its scene again (a plan whose rooms change colour) leaves its old meshes
// behind; the Nintendo 3DS renderer lets go of them after a second (nextFrame), and so must the
// planner, or their vertices stay in memory for as long as the program runs.
func TestAMeshNoLongerInTheSceneIsLetGo(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	world := scene.New()
	old := litTriangle()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: old}}
	planAndDraw(planner, world)
	forgotten := weak.Make(old)
	old = nil
	const framesLater = 600 // ten seconds at 60 frames a second
	for range framesLater {
		world.Nodes[0].Mesh = litTriangle()
		planAndDraw(planner, world)
	}
	runtime.GC()
	if forgotten.Value() != nil {
		test.Fatal("the planner still holds a mesh left out of the scene ten seconds ago")
	}
	runtime.KeepAlive(planner) // the planner goes on drawing frames
}

// Instances left out of the scene are let go the same way: their grid and batches go with them.
func TestInstancesNoLongerInTheSceneAreLetGo(test *testing.T) {
	planner := NewPlanner(MergingStore{})
	world := scene.New()
	old := inFrontOfTheCamera()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle(), Instances: old}}
	planAndDraw(planner, world)
	forgotten := weak.Make(old)
	old = nil
	const framesLater = 600 // ten seconds at 60 frames a second
	for range framesLater {
		world.Nodes[0].Instances = inFrontOfTheCamera()
		planAndDraw(planner, world)
	}
	runtime.GC()
	if forgotten.Value() != nil {
		test.Fatal("the planner still holds instances left out of the scene ten seconds ago")
	}
	runtime.KeepAlive(planner)
}

// inFrontOfTheCamera makes one instance where lookingDownMinusZ sees it.
func inFrontOfTheCamera() *scene.Instances {
	return &scene.Instances{Transforms: []graphics.Matrix{graphics.Translate(graphics.Vector{0, 0, -10, 0})}}
}

// planAndDraw plans a frame and asks for each mesh to draw, as a backend does.
func planAndDraw(planner *Planner, world *scene.Scene) {
	frame := planner.Plan(world, lookingDownMinusZ, 800, 600, ShadowSettings{})
	for _, command := range frame.Commands {
		if command.Node.Instances != nil {
			planner.InstanceBatches(command, frame.View, MainPass)
			continue
		}
		planner.MeshToDraw(command, frame.View)
	}
}
