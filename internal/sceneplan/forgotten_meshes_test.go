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

// A program that moves to a smaller scene (another level, a closed document) must not keep the
// larger one's meshes, and their textures, alive through the planner.
func TestTheMeshesOfALargerSceneLeftBehindAreLetGo(test *testing.T) {
	test.Skip("hunter: the planner reuses its command lists (and the seabed's) by cutting them to [:0], so the Commands past the new length still point at the old scene's nodes: after moving from ten meshes to one, nine stay alive as long as the planner does (severity 2)")
	planner := NewPlanner(MergingStore{})
	larger := scene.New()
	larger.Environment.Water = &scene.Water{Size: 100}
	var left []weak.Pointer[scene.Mesh]
	const meshes = 10
	for range meshes {
		mesh := litTriangle()
		left = append(left, weak.Make(mesh))
		larger.Nodes = append(larger.Nodes, &scene.Node{Transform: graphics.Identity(), Mesh: mesh})
	}
	planAndDraw(planner, larger)
	larger = nil
	smaller := scene.New()
	smaller.Environment.Water = &scene.Water{Size: 100}
	smaller.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: litTriangle()}}
	const framesLater = 300 // five seconds at 60 frames a second
	for range framesLater {
		planAndDraw(planner, smaller)
	}
	runtime.GC()
	for index, pointer := range left {
		if pointer.Value() != nil {
			test.Fatalf("mesh %d of the scene left five seconds ago is still held", index)
		}
	}
	runtime.KeepAlive(planner)
}

// A group of instances that leaves the frame long enough to be swept (the camera turned away for
// a couple of seconds) and comes back must not cost the backend new buffers each time: the store
// has no way to free the ones the sweep dropped, so they would stay on the GPU for good.
func TestAGroupBackAfterASweepGetsNoNewBuffersTheOldOnesAreLost(test *testing.T) {
	test.Skip("hunter: the sweep drops an unseen group's instance grid with its batch handles, and BatchStore has no release, so OpenGL's vertex arrays and instance buffers (and Metal's buffers) of a group out of view for two seconds are never freed; each return makes new ones (severity 2)")
	instances := inFrontOfTheCamera()
	node := &scene.Node{Transform: graphics.Identity(), Mesh: cube(2), Instances: instances}
	world := scene.New()
	store := &handleStore{}
	planner := NewPlanner(store)
	const returns = 5
	const framesAway = 3 * framesBetweenSweeps
	for range returns {
		world.Nodes = []*scene.Node{node}
		planAndDraw(planner, world)
		world.Nodes = nil
		for range framesAway {
			planAndDraw(planner, world)
		}
	}
	if store.made != 1 {
		test.Fatalf("a group shown %d times made %d batch handles and none were freed; want 1 reused", returns, store.made)
	}
}

// A mesh drawn every other frame is asked for in every generation, so it is never measured again.
func TestAMeshDrawnEveryOtherFrameKeepsItsBox(test *testing.T) {
	mesh := litTriangle()
	world := scene.New()
	planner := NewPlanner(MergingStore{})
	node := &scene.Node{Transform: graphics.Identity(), Mesh: mesh}
	for frame := range 4 * framesBetweenSweeps {
		world.Nodes = nil
		if frame%2 == 0 {
			world.Nodes = []*scene.Node{node}
		}
		planAndDraw(planner, world)
		if _, found := planner.meshBoxes.boxes[mesh]; frame > 0 && !found {
			test.Fatalf("frame %d: the box of a mesh drawn every other frame was forgotten", frame)
		}
	}
}
