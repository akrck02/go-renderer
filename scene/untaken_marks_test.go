package scene

import (
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// UntakenMarks is how a renderer's tests learn that it forgot a mark: it names each one left, and
// none once each was taken as the contract says (ClearDirty, TakeChanges).
func TestUntakenMarksNamesEachMarkUntilARendererTakesIt(test *testing.T) {
	mesh := &Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Dirty: true}
	instances := &Instances{Transforms: []graphics.Matrix{graphics.Identity()}, Changed: []int{0}}
	variation := &LevelVariation{Dirty: true}
	world := New()
	world.Nodes = []*Node{{Name: "rock", Mesh: mesh}, {Name: "trees", Mesh: mesh, Instances: instances},
		{Name: "hidden", Mesh: &Mesh{Dirty: true}, Hidden: true}}
	world.Environment.Water = &Water{Variation: variation}
	if untaken := world.UntakenMarks(); len(untaken) != 4 {
		test.Fatalf("untaken marks %q, want the rock's and the trees' mesh, the trees' instances and the water's", untaken)
	}
	mesh.ClearDirty()
	instances.TakeChanges()
	variation.ClearDirty()
	if untaken := world.UntakenMarks(); len(untaken) != 0 {
		test.Errorf("marks taken as the contract says are still listed: %q", untaken)
	}
}
