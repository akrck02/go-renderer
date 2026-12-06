package scene

import (
	"fmt"
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// Hunter q, round 125: Walk without recursion (b74, c52ace5) and without identity products (b75,
// 7221c88), against a scene edited while it is walked and a tree deeper than the walk's list
// keeps on the stack.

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
