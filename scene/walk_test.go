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
