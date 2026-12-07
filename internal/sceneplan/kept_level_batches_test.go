package sceneplan

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// Hunter q, round 232: BatchForgetter's comment promises that "a store that is not one keeps its
// batches, and the planner keeps their handles for the groups to come, as dropping them would
// lose the store's buffers for good". resetLevels drops the batches of the levels a mesh no
// longer has whether or not the store could free them: forgetBatches says it could not, and the
// handles go anyway. In a store that cannot forget (Metal's), every time a mesh loses a simpler
// version and gets it back (a program that trims and restores its levels of detail, an editor
// toggling them), the old batch's buffers are lost and a new one is made.

// A store that cannot free a batch keeps the one of a level its mesh lost: when the level comes
// back, the batch is taken up again instead of a new one being made.
func TestAStoreThatCannotForgetKeepsTheBatchOfALevelTakenAway(test *testing.T) {
	test.Skip("hunter: resetLevels drops a lost level's batch in a store that cannot free it (round 232)")
	mesh := cube(2)
	simpler := []scene.DetailLevel{{Mesh: litTriangle(), ScreenSize: 0.5}}
	mesh.Details = simpler
	instances := inFrontOfTheCamera()
	instances.Transforms = append(instances.Transforms, graphics.Translate(graphics.Vector{0, 0, -200, 0}))
	world := scene.New()
	world.Nodes = []*scene.Node{{Transform: graphics.Identity(), Mesh: mesh, Instances: instances}}
	store := &handleStore{}
	planner := NewPlanner(store)
	planAndDraw(planner, world)
	if store.made != 2 {
		test.Fatalf("a mesh with two levels, near and far, made %d batches, want 2", store.made)
	}
	const cycles = 5
	for range cycles {
		mesh.Details = nil
		planAndDraw(planner, world)
		mesh.Details = simpler
		planAndDraw(planner, world)
	}
	if store.made != 2 {
		test.Errorf("taking the simpler level away and back %d times made %d batches in a store that cannot free one; want the 2 kept",
			cycles, store.made)
	}
}
