package scene

import (
	"math"
	"math/rand"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// The ground index checks at each question that the walkable nodes are those it was built from,
// with the same meshes, where they were; and Node.Ground makes a node walkable whatever its mesh
// says.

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

// A walkable node that moves gets its own part of the ground's index, built again where it goes,
// while the rest stays as built.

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

// A walkable node added after the ground was first asked for is ground where it is, without
// InvalidateGround: the renderer's change table asks for that call only after a walkable mesh's
// vertices change. Moving and hiding are TestRaftsThatMoveStopAndHideAreFoundWhereTheyAre's.
func TestAWalkableNodeAddedLaterIsGround(test *testing.T) {
	world := New()
	world.Nodes = []*Node{raftAt(0, 1)}
	world.GroundHeight(5, 5)
	world.Nodes = append(world.Nodes, raftAt(100, 2))
	if height, found := world.GroundHeight(105, 5); !found || height != 2 {
		test.Errorf("a walkable node added later is at %v, %v; want 2", height, found)
	}
}

// walkableHeights measures the lowest and highest corner of every visible walkable mesh, one by
// one: what GroundHeights must say, however its index follows the scene.
func walkableHeights(world *Scene) (lowest, highest float32) {
	lowest, highest = float32(math.Inf(1)), float32(math.Inf(-1))
	world.Walk(func(node *Node, matrix graphics.Matrix) {
		if !isGroundSource(node) {
			return
		}
		for index := uint32(0); int(index) < node.Mesh.VertexCount(); index++ {
			height := matrix.Apply(node.Mesh.Vertex(index))[1]
			lowest, highest = min(lowest, height), max(highest, height)
		}
	})
	return lowest, highest
}

// A search for the ground along a ray covers the ground's heights, so they must follow the
// scene: a raft carried up and down, the island hidden and shown again.
func TestTheGroundsHeightsFollowWhatMovesAndHides(test *testing.T) {
	const steps = 300
	random := rand.New(rand.NewSource(1))
	world, raft := islandAndRaft()
	island := world.Nodes[0]
	for step := range steps {
		switch random.Intn(3) {
		case 0:
			raft.Transform = graphics.Translate(graphics.Vector{random.Float32() * 20, random.Float32()*60 - 30, 0})
		case 1:
			island.Hidden = !island.Hidden
		case 2:
			raft.Hidden = !raft.Hidden
		}
		lowest, highest, found := world.GroundHeights()
		wantLowest, wantHighest := walkableHeights(world)
		if found != (wantLowest <= wantHighest) || found && (lowest != wantLowest || highest != wantHighest) {
			test.Fatalf("step %d: the ground's heights are %v to %v (%v), want %v to %v", step, lowest, highest, found, wantLowest, wantHighest)
		}
	}
}

// islandAndRaft is a scene with a detailed walkable island and a raft over it, as a program that
// moves the raft every frame has.
func islandAndRaft() (*Scene, *Node) {
	raft := raftAt(0, 1)
	world := New()
	world.Nodes = []*Node{{Mesh: bumpyGround(60)}, raft}
	return world, raft
}

// A raft moving every frame is found where it goes, and the island's index is not built again
// with it: only the raft's own part is, so a frame costs the raft's triangles, not the island's.
func TestARaftMovingEveryFrameKeepsTheIslandsIndex(test *testing.T) {
	world, raft := islandAndRaft()
	world.GroundHeight(5, 5)
	raft.Transform = graphics.Translate(graphics.Vector{0, 10, 0})
	world.GroundHeight(5, 5) // the raft's first move takes it out of the island's index
	island := world.ground
	for frame := range 10 {
		offset := float32(frame)
		raft.Transform = graphics.Translate(graphics.Vector{offset, 10, 0})
		height, found := world.GroundHeight(offset+5, 5)
		if !found || height != 11 {
			test.Fatalf("at frame %d the raft is at %v (%v), want 11", frame, height, found)
		}
	}
	if world.ground != island {
		test.Error("the island's index was built again while only the raft moved")
	}
	if height, _ := world.GroundHeight(30, 30); height >= 10 {
		test.Errorf("the island at (30, 30) is %v high: the raft's old place is still ground", height)
	}
}

// A walkable node whose matrix holds a NaN (a position worked out from nothing) has no ground,
// and asking again does not build the index again: NaN is not equal to itself, which made every
// question rebuild it.
func TestANotANumberMatrixDoesNotRebuildTheGroundAtEveryQuestion(test *testing.T) {
	world, raft := islandAndRaft()
	notANumber := float32(math.NaN())
	raft.Transform = graphics.Translate(graphics.Vector{notANumber, 0, 0})
	world.GroundHeight(5, 5)
	built := world.ground
	for range 3 {
		world.GroundHeight(5, 5)
	}
	if world.ground != built {
		test.Error("the index was built again with nothing changed")
	}
	if built.placed[1].part != nil {
		test.Error("the raft's part was built again with nothing changed")
	}
}

// slopedSquare is a walkable square ten units a side, one unit high along z = 0 and three along
// z = 10.
func slopedSquare() *Mesh {
	return &Mesh{Positions: []float32{0, 1, 0, 10, 1, 0, 10, 3, 10, 0, 3, 10}, Indices: []uint32{0, 1, 2, 0, 2, 3}, Ground: true}
}

// The ground is found on its corners, its edges and its inner diagonal, and nowhere past them.
func TestTheGroundIsFoundOnItsEdgesAndNotPastThem(test *testing.T) {
	world := New()
	world.Nodes = []*Node{{Mesh: slopedSquare()}}
	for _, sample := range []struct {
		x, z, height float32
	}{{0, 0, 1}, {10, 10, 3}, {10, 0, 1}, {0, 10, 3}, {5, 5, 2}, {10, 5, 2}, {5, 10, 3}} {
		if height, found := world.GroundHeight(sample.x, sample.z); !found || height != sample.height {
			test.Errorf("at (%v, %v): %v, %v; want %v", sample.x, sample.z, height, found, sample.height)
		}
	}
	for _, outside := range [][2]float32{{-0.5, 5}, {11, 5}, {5, 10.5}, {5, -20}} {
		if _, found := world.GroundHeight(outside[0], outside[1]); found {
			test.Errorf("ground found at (%v, %v), outside the square", outside[0], outside[1])
		}
	}
}

// A ground deep in a tree is placed by every transform above it.
func TestAGroundDeepInATreeIsPlacedByItsAncestors(test *testing.T) {
	ground := &Node{Mesh: slopedSquare(), Transform: graphics.Translate(graphics.Vector{0, 1, 0, 0})}
	node := ground
	const depth = 20
	for range depth {
		node = &Node{Transform: graphics.Translate(graphics.Vector{1, 0, 0, 0}), Children: []*Node{node}}
	}
	world := New()
	world.Nodes = []*Node{node}
	if height, found := world.GroundHeight(depth+5, 5); !found || height != 3 {
		test.Fatalf("the ground moved %d units along x by its ancestors: %v, %v at its middle; want 3", depth, height, found)
	}
	if _, found := world.GroundHeight(5, 5); found {
		test.Fatal("the ground is still found where it was before its ancestors moved it")
	}
}

// square returns a walkable 10 by 10 square at a height, as two triangles.
func square(height float32) *Mesh {
	return &Mesh{
		Positions: []float32{0, height, 0, 10, height, 0, 10, height, 10, 0, height, 10},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
		Ground:    true,
	}
}

func TestGroundHeightIsTheHighestWalkableSurfaceUnderThePoint(test *testing.T) {
	world := New()
	world.Nodes = []*Node{
		{Mesh: square(3), Transform: graphics.Translate(graphics.Vector{5, 0, 0, 0})},
		{Mesh: square(1)},
		{Mesh: square(9), Hidden: true},
		{Mesh: &Mesh{Positions: square(7).Positions, Indices: square(7).Indices}}, // not walkable
	}
	cases := []struct {
		x, z   float32
		height float32
		found  bool
	}{
		{2, 5, 1, true},   // only the first square
		{7, 5, 3, true},   // both squares: the higher one, moved by its node
		{14, 5, 3, true},  // only the moved square
		{-1, 5, 0, false}, // beside every square
		{5, 20, 0, false}, // past every square
	}
	for _, each := range cases {
		height, found := world.GroundHeight(each.x, each.z)
		if found != each.found || (found && height != each.height) {
			test.Errorf("GroundHeight(%v, %v) = %v, %v; want %v, %v", each.x, each.z, height, found, each.height, each.found)
		}
	}
}

func TestGroundHeightSeesChangesOnlyAfterInvalidateGround(test *testing.T) {
	world := New()
	world.Nodes = []*Node{{Mesh: square(1)}}
	if height, _ := world.GroundHeight(5, 5); height != 1 {
		test.Fatalf("height %v, want 1", height)
	}
	world.Nodes[0].Mesh = square(4)
	world.InvalidateGround()
	if height, _ := world.GroundHeight(5, 5); height != 4 {
		test.Fatalf("height %v after InvalidateGround, want 4", height)
	}
}

func TestAnEmptySceneHasNoGround(test *testing.T) {
	if _, found := New().GroundHeight(0, 0); found {
		test.Fatal("an empty scene has ground")
	}
}

// A camera that keeps to the ground asks GroundHeight at every frame: while no node moved, the
// question walks the scene to check the index still holds, and allocates nothing.
func TestAskingForTheGroundAgainWhileNothingMovedAllocatesNothing(test *testing.T) {
	world := New()
	parent := &Node{Children: []*Node{{Mesh: bumpyGround(4)}, {Mesh: bumpyGround(4)}}}
	world.Nodes = []*Node{{Mesh: bumpyGround(4)}, parent, {Mesh: bumpyGround(4)}}
	world.GroundHeight(1, 1)
	if allocations := testing.AllocsPerRun(10, func() { world.GroundHeight(1, 1) }); allocations != 0 {
		test.Errorf("asking for the ground again allocated %v times", allocations)
	}
}
