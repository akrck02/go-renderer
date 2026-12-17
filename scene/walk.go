package scene

import "github.com/akrck02/go-renderer/graphics"

// walkLevel is one level of a walk down the tree of nodes: the nodes of that level still to visit,
// and the world matrix of their parent.
type walkLevel struct {
	nodes       []*Node
	parentWorld graphics.Matrix
}

// walkLevelsOnStack is how many levels a walk's list holds before it grows onto the heap: deeper
// than most scenes, so a walk allocates nothing, and at 88 bytes a level small enough for a
// console's fixed stack (the 3DS's is 128 KiB).
const walkLevelsOnStack = 16

// nextVisibleNode takes the next visible node off the walk's levels, with its parent's world
// matrix, and gives the levels left; nil when the walk is over. Hidden nodes are skipped with
// everything under them, and so are nil ones, which a visitor's slices.Delete leaves at the end of
// a list the walk still holds. The matrix is the level's own, not a copy, and holds until the levels
// are added to.
func nextVisibleNode(levels []walkLevel) (*Node, *graphics.Matrix, []walkLevel) {
	for len(levels) > 0 {
		level := &levels[len(levels)-1]
		if len(level.nodes) == 0 {
			levels = levels[:len(levels)-1]
			continue
		}
		node := level.nodes[0]
		level.nodes = level.nodes[1:]
		if node != nil && !node.Hidden {
			return node, &level.parentWorld, levels
		}
	}
	return nil, nil, levels
}

// descend adds the node's children to the walk's levels, to be visited next, under its world
// matrix.
func descend(levels []walkLevel, node *Node, world graphics.Matrix) []walkLevel {
	if len(node.Children) == 0 {
		return levels
	}
	return append(levels, walkLevel{nodes: node.Children, parentWorld: world})
}

// placedUnder is the node's world matrix, its own transform under its parent's world matrix. Most
// nodes need no product: a root's parent is the identity, and many children are not moved within
// their parent (a lantern in its lamp); comparing is a quarter of what multiplying costs.
func placedUnder(parentWorld *graphics.Matrix, node *Node) graphics.Matrix {
	if isUnmoved(node.Transform) {
		return *parentWorld
	}
	if *parentWorld == graphics.Identity() {
		return node.Transform
	}
	return parentWorld.Multiply(node.Transform)
}

// isUnmoved tells whether a node's transform leaves it where its parent is: the identity, or the
// zero matrix a node made without one has, which stands for the identity.
func isUnmoved(transform graphics.Matrix) bool {
	return transform == graphics.Identity() || transform == graphics.Matrix{}
}
