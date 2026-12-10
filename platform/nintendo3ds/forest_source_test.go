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

// A node and its second primitive's child share one Instances, each with its own mesh: each keeps
// its forest, and only a forest the frame has not drawn is handed to a node given a new mesh.
func TestOnlyAForestNotDrawnThisFrameIsHandedToANewMesh(test *testing.T) {
	const frame = 10
	instances := &scene.Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
	trunk, crown, newCrown := &scene.Mesh{}, &scene.Mesh{}, &scene.Mesh{}
	trunkForest := &mergedForest{lastDrawn: frame}
	crownForest := &mergedForest{lastDrawn: frame - 1}
	forests := map[forestKey]*mergedForest{
		{instances: instances, mesh: trunk}: trunkForest,
		{instances: instances, mesh: crown}: crownForest,
	}
	if taken := takeReplacedForest(forests, instances, frame); taken != crownForest {
		test.Fatalf("took %p, want the crown's forest %p, the one not drawn this frame", taken, crownForest)
	}
	forests[forestKey{instances: instances, mesh: newCrown}] = crownForest
	crownForest.lastDrawn = frame
	if taken := takeReplacedForest(forests, instances, frame); taken != nil {
		test.Errorf("took %p from a frame that drew every forest of these instances", taken)
	}
	if forests[forestKey{instances: instances, mesh: trunk}] != trunkForest {
		test.Error("the trunk lost its forest")
	}
}
