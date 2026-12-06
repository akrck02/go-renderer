package scene

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// Hunter q, round 123: since b73 a walkable node that moves gets its own part of the ground's
// index, built again where it goes, while the rest stays as built.

// raftAt is a walkable raft, a square 10 units a side at a height, placed at x.
func raftAt(x, height float32) *Node {
	return &Node{Transform: graphics.Translate(graphics.Vector{x, 0, 0}), Mesh: squareAt(height), Ground: true}
}

// Rafts that move, stop, move again, are hidden while moving, and come back, are each found
// where they are at every question, and never where they were.
func TestRaftsThatMoveStopAndHideAreFoundWhereTheyAre(test *testing.T) {
	first, second, third := raftAt(0, 1), raftAt(100, 2), raftAt(200, 3)
	world := New()
	world.Nodes = []*Node{first, second, third}
	expect := func(step string, x, wantHeight float32, wantFound bool) {
		test.Helper()
		if height, found := world.GroundHeight(x+5, 5); found != wantFound || found && height != wantHeight {
			test.Errorf("%s: at x %v the ground is %v, %v; want %v, %v", step, x+5, height, found, wantHeight, wantFound)
		}
	}
	expect("before", 100, 2, true)
	for step := range 5 { // two rafts drift, frame after frame
		first.Transform = graphics.Translate(graphics.Vector{float32(20 * (step + 1)), 0, 0})
		second.Transform = graphics.Translate(graphics.Vector{float32(100 + 30*(step+1)), 0, 0})
		expect("drifting first", float32(20*(step+1)), 1, true)
		expect("drifting second", float32(100+30*(step+1)), 2, true)
	}
	expect("where the first drifted from", 0, 0, false)
	expect("the third, still", 200, 3, true)
	for range 3 { // the first stops; the second keeps going
		second.Transform = graphics.Translate(graphics.Vector{300, 0, 0})
		expect("stopped first", 100, 1, true)
	}
	second.Hidden = true
	expect("the hidden second", 300, 0, false)
	first.Transform = graphics.Translate(graphics.Vector{400, 0, 0})
	expect("the first, moving again", 400, 1, true)
	expect("where the first stopped", 100, 0, false)
	second.Hidden, second.Transform = false, graphics.Translate(graphics.Vector{500, 0, 0})
	expect("the second, back and moved", 500, 2, true)
	expect("where the second hid", 300, 0, false)
	third.Mesh = squareAt(7)
	expect("the third, its mesh swapped", 200, 7, true)
}
