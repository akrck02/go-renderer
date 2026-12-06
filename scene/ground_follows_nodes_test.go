package scene

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// Hunter q, round 113: the quest's table of what to tell the renderer after a change (lesson 2,
// "Telling the renderer what changed") says a node's Transform or Hidden needs nothing, as they
// are read every frame, and asks for InvalidateGround only after changing a walkable mesh. A
// program that moves a raft, hides a drawbridge or adds a walkable node follows that table.

// raftScene is a scene with one walkable node: a square 10 units a side at height 1, over (0, 0)
// to (10, 10) before its transform.
func raftScene() (*Scene, *Node) {
	raft := &Node{Transform: graphics.Identity(), Mesh: &Mesh{Ground: true,
		Positions: []float32{0, 1, 0, 10, 1, 0, 10, 1, 10, 0, 1, 10}, Indices: []uint32{0, 2, 1, 0, 3, 2}}}
	world := New()
	world.Nodes = []*Node{raft}
	return world, raft
}

// After a walkable node moves, is hidden, or is added, as the table says such changes need no
// call, GroundHeight finds the ground where it is now.
func TestTheGroundFollowsWalkableNodesMovedHiddenOrAdded(test *testing.T) {
	test.Skip("hunter: GroundHeight keeps the index built at its first call until InvalidateGround, so a walkable node moved, hidden or added later is not seen where it is, though the quest's table says a Transform or Hidden needs nothing (severity 2, pre-existing)")
	test.Run("moved", func(test *testing.T) {
		world, raft := raftScene()
		world.GroundHeight(5, 5)
		raft.Transform = graphics.Translate(graphics.Vector{100, 0, 0})
		if _, found := world.GroundHeight(105, 5); !found {
			test.Error("the moved raft is not ground where it went")
		}
	})
	test.Run("hidden", func(test *testing.T) {
		world, raft := raftScene()
		world.GroundHeight(5, 5)
		raft.Hidden = true
		if _, found := world.GroundHeight(5, 5); found {
			test.Error("the hidden raft is still ground")
		}
	})
	test.Run("added", func(test *testing.T) {
		world, raft := raftScene()
		world.GroundHeight(5, 5)
		world.Nodes = append(world.Nodes, &Node{Transform: graphics.Translate(graphics.Vector{0, 0, 100}), Mesh: raft.Mesh})
		if _, found := world.GroundHeight(5, 105); !found {
			test.Error("a walkable node added later is not ground")
		}
	})
}
