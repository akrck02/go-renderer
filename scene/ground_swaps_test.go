package scene

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// Hunter q, round 119: since b71 the ground index checks at each question that the walkable nodes
// are those it was built from, with the same meshes, where they were; and Node.Ground makes a node
// walkable whatever its mesh says.

// squareAt is a mesh not marked as ground: a square 10 units a side at a height, over (0, 0) to
// (10, 10).
func squareAt(height float32) *Mesh {
	return &Mesh{Positions: []float32{0, height, 0, 10, height, 0, 10, height, 10, 0, height, 10}, Indices: []uint32{0, 2, 1, 0, 3, 2}}
}

// A mesh swapped on a walkable node, its Ground mark taken off, and the node put under a parent
// that moves it, are each seen at the next question, without InvalidateGround.
func TestTheGroundSeesAMeshSwappedAMarkTakenOffAndANodeReparented(test *testing.T) {
	deck := &Node{Transform: graphics.Identity(), Mesh: squareAt(1), Ground: true}
	world := New()
	world.Nodes = []*Node{deck}
	if height, found := world.GroundHeight(5, 5); !found || height != 1 {
		test.Fatalf("the deck is at %v, %v, want 1", height, found)
	}
	deck.Mesh = squareAt(3)
	if height, _ := world.GroundHeight(5, 5); height != 3 {
		test.Errorf("after its mesh was swapped the deck is at %v, want 3", height)
	}
	raft := &Node{Transform: graphics.Translate(graphics.Vector{100, 0, 0})}
	world.Nodes = []*Node{raft}
	raft.Children = []*Node{deck}
	if _, found := world.GroundHeight(105, 5); !found {
		test.Error("the deck put on the raft is not ground where the raft took it")
	}
	deck.Ground = false
	if _, found := world.GroundHeight(105, 5); found {
		test.Error("the deck is still ground after its mark was taken off")
	}
}
