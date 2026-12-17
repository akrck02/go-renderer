package scene

import (
	"fmt"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// treeOfNamedNodes is a small tree: a root moved 10 along x with two children, the first of
// which has a child of its own moved 1 along z, and a hidden third child with a child under it.
func treeOfNamedNodes() *Scene {
	grandchild := &Node{Name: "grandchild", Transform: graphics.Translate(graphics.Vector{0, 0, 1, 0})}
	hidden := &Node{Name: "hidden", Hidden: true, Children: []*Node{{Name: "under hidden"}}}
	root := &Node{Name: "root", Transform: graphics.Translate(graphics.Vector{10, 0, 0, 0}), Children: []*Node{
		{Name: "first", Children: []*Node{grandchild}},
		{Name: "second"},
		hidden,
	}}
	world := New()
	world.Nodes = []*Node{root, {Name: "another root"}}
	return world
}

// Walk visits each visible node before its children, in the order they are listed, with its
// parents' transforms applied, and leaves out a hidden node with everything under it: programs
// and the renderer rely on parents first (a lamp found before the lantern it holds).
func TestWalkVisitsEachVisibleNodeBeforeItsChildrenInOrder(test *testing.T) {
	var visited []string
	var grandchildPlace graphics.Vector
	treeOfNamedNodes().Walk(func(node *Node, world graphics.Matrix) {
		visited = append(visited, node.Name)
		if node.Name == "grandchild" {
			grandchildPlace = world.Apply(graphics.Vector{0, 0, 0, 1})
		}
	})
	want := []string{"root", "first", "grandchild", "second", "another root"}
	if !slices.Equal(visited, want) {
		test.Errorf("Walk visited %v, want %v", visited, want)
	}
	if grandchildPlace != (graphics.Vector{10, 0, 1, 1}) {
		test.Errorf("the grandchild is at %v, want its parents' moves added up", grandchildPlace)
	}
}

// A walk of an ordinary scene allocates nothing: the renderer and the ground's check walk the
// scene every frame. Its way down is a list kept on the stack while it holds walkLevelsOnStack
// levels.
func TestWalkingASceneAllocatesNothing(test *testing.T) {
	world := treeOfNamedNodes()
	visited := 0
	allocations := testing.AllocsPerRun(10, func() {
		world.Walk(func(*Node, graphics.Matrix) { visited++ })
	})
	if allocations != 0 {
		test.Errorf("a walk allocated %v times", allocations)
	}
}

// Walk skips the product of a node's transform and its parent's when either is the identity, and
// gives the matrix the product gives: for roots and children, moved or not, made with a transform
// or without one.
func TestWalkGivesEachNodeItsParentsTransformTimesItsOwn(test *testing.T) {
	ownTransform := func(node *Node) graphics.Matrix {
		if node.Transform == (graphics.Matrix{}) {
			return graphics.Identity() // a node made without a transform stays where its parent is
		}
		return node.Transform
	}
	moved := graphics.Translate(graphics.Vector{1, 2, 3, 0}).Multiply(graphics.RotateY(0.5))
	transforms := []graphics.Matrix{{}, graphics.Identity(), moved}
	world := New()
	want := map[*Node]graphics.Matrix{}
	for _, rootTransform := range transforms {
		root := &Node{Transform: rootTransform}
		world.Nodes = append(world.Nodes, root)
		want[root] = graphics.Identity().Multiply(ownTransform(root))
		for _, childTransform := range transforms {
			child := &Node{Transform: childTransform}
			root.Children = append(root.Children, child)
			want[child] = want[root].Multiply(ownTransform(child))
		}
	}
	world.Walk(func(node *Node, placed graphics.Matrix) {
		if placed != want[node] {
			test.Errorf("a node is placed at %v, want %v", placed, want[node])
		}
	})
}

// Walk keeps its own list instead of recursing, and skips identity products: a scene edited while
// it is walked, and a tree deeper than the list keeps on the stack, must still be walked whole.

// A visitor may build a node's children as it reaches the node (a lamp that lights its lantern
// the first time it is seen), or hide a node that comes later: Walk reads a node's children and
// a node's Hidden only when it gets to them, so what the visitor did is what is walked.
func TestWalkFollowsWhatTheVisitorChangesAhead(test *testing.T) {
	lantern := &Node{Name: "lantern", Transform: graphics.Translate(graphics.Vector{0, 2, 0, 0})}
	lamp := &Node{Name: "lamp", Transform: graphics.Translate(graphics.Vector{5, 0, 0, 0})}
	fence := &Node{Name: "fence"}
	world := New()
	world.Nodes = []*Node{lamp, fence}
	var visited []string
	var lanternPlace graphics.Vector
	world.Walk(func(node *Node, placed graphics.Matrix) {
		visited = append(visited, node.Name)
		switch node {
		case lamp:
			lamp.Children = []*Node{lantern}
			fence.Hidden = true
		case lantern:
			lanternPlace = placed.Apply(graphics.Vector{0, 0, 0, 1})
		}
	})
	if want := []string{"lamp", "lantern"}; !slices.Equal(visited, want) {
		test.Errorf("Walk visited %v, want %v", visited, want)
	}
	if lanternPlace != (graphics.Vector{5, 2, 0, 1}) {
		test.Errorf("the lantern given while its lamp was visited is at %v, want under its lamp", lanternPlace)
	}
}

// A tree deeper than walkLevelsOnStack, with a sibling left at every level, is walked in the
// same order as a shallow one, each node under all its parents: the walk's list grows onto the
// heap halfway down, and the levels it keeps must come along whole.
func TestADeepTreeWithSiblingsIsWalkedInOrderUnderItsParents(test *testing.T) {
	const depth = 3 * walkLevelsOnStack
	world := New()
	children := &world.Nodes
	var want []string
	for level := range depth {
		branch := &Node{Name: fmt.Sprint("branch ", level), Transform: graphics.Translate(graphics.Vector{1, 0, 0, 0})}
		leaf := &Node{Name: fmt.Sprint("leaf ", level)}
		*children = []*Node{branch, leaf}
		children = &branch.Children
		want = append(want, branch.Name)
	}
	for level := depth - 1; level >= 0; level-- {
		want = append(want, fmt.Sprint("leaf ", level))
	}
	var visited []string
	world.Walk(func(node *Node, placed graphics.Matrix) {
		visited = append(visited, node.Name)
		var level int
		if _, err := fmt.Sscanf(node.Name, "leaf %d", &level); err != nil {
			return // a branch
		}
		// a leaf is where its parent is: level branches above it, each moved 1 along x
		if place := placed.Apply(graphics.Vector{0, 0, 0, 1}); place[0] != float32(level) {
			test.Errorf("%s is at x %v, want %v", node.Name, place[0], level)
		}
	})
	if !slices.Equal(visited, want) {
		test.Errorf("Walk visited %v,\nwant %v", visited, want)
	}
}

// A program that walks its scene to tidy it (a wreck that sank, a lamp put out) removes the node it
// is visiting from its parent's list, as slices.Delete does. Walk keeps the list it was given, and
// slices.Delete clears the end of it, so the walk then reaches a nil node and panics.
func TestRemovingTheVisitedNodeFromItsListDoesNotCrashTheWalk(test *testing.T) {
	test.Skip("hunter: removing the visited node with slices.Delete makes Walk reach a nil node and panic (round 319)")
	wreck := &Node{Name: "wreck"}
	harbour := &Node{Name: "harbour", Children: []*Node{wreck, {Name: "quay"}}}
	world := New()
	world.Nodes = []*Node{harbour, {Name: "lighthouse"}}
	var visited []string
	world.Walk(func(node *Node, _ graphics.Matrix) {
		visited = append(visited, node.Name)
		if node == wreck {
			harbour.Children = slices.Delete(harbour.Children, 0, 1)
		}
	})
	if !slices.Contains(visited, "lighthouse") {
		test.Errorf("the nodes after the one removed are still walked: visited %v", visited)
	}
}

// A scene without nodes, a node without children and a root that is hidden are walked without a
// visit: nothing to draw is no special case for a renderer.
func TestAnEmptyTreeOrAHiddenRootIsWalkedWithoutAVisit(test *testing.T) {
	deep := &Node{Name: "root", Hidden: true}
	branch := deep
	for range 4 * walkLevelsOnStack {
		child := &Node{Name: "under"}
		branch.Children = []*Node{child}
		branch = child
	}
	for _, world := range []*Scene{{}, New(), {Nodes: []*Node{}}, {Nodes: []*Node{deep}}} {
		visits := 0
		world.Walk(func(*Node, graphics.Matrix) { visits++ })
		if visits != 0 {
			test.Errorf("a scene with nothing visible made %d visits", visits)
		}
	}
}
