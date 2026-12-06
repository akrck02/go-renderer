package nintendo3ds

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
	"github.com/akrck02/go-renderer/scene"
)

// A forest is merged again when its tree's mesh is edited, not only when the trees move: a program
// that reshapes the tree (a season's leaves) must see the new shape on every tree.
func TestAForestIsMergedAgainWhenItsMeshIsEdited(test *testing.T) {
	tree := &scene.Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}}
	node := &scene.Node{Mesh: tree, Instances: &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}}
	merged := forestSourceOf(node)
	if forestSourceOf(node) != merged {
		test.Fatal("an untouched forest reads as changed")
	}
	tree.Positions[4] = 2
	tree.Dirty = true
	if forestSourceOf(node) == merged {
		test.Error("an edited tree mesh leaves the forest as it was merged")
	}
}
