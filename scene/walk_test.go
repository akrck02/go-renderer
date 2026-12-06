package scene

import (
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
