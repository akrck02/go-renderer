package scene

import (
	"slices"
	"testing"

	"github.com/akrck02/go-renderer/graphics"
)

// tenInstances is a set of ten instances, every one where it was made.
func tenInstances() *Instances {
	return &Instances{Transforms: make([]graphics.Matrix, 10)}
}

// Two renderers drawing one set of instances each find the instances a simulation changed, however
// many of them took the marks before.
func TestEveryRendererFindsTheInstancesThatChanged(test *testing.T) {
	instances := tenInstances()
	first, second := instances.TakeChanges(), instances.TakeChanges()
	instances.MarkChanged(3, 7)
	first = takeAndExpect(test, instances, first, []int{3, 7})
	second = takeAndExpect(test, instances, second, []int{3, 7})
	instances.MarkChanged(5)
	takeAndExpect(test, instances, first, []int{5})
	takeAndExpect(test, instances, second, []int{5})
}

// takeAndExpect takes the instances' marks and checks the changes a renderer that last saw a
// version finds, returning the version it reaches.
func takeAndExpect(test *testing.T, instances *Instances, seen uint64, want []int) uint64 {
	test.Helper()
	version := instances.TakeChanges()
	changed, whole := instances.ChangedSince(seen)
	if whole || !slices.Equal(changed, want) {
		test.Errorf("since version %d: got %v (whole %v), want %v", seen, changed, whole, want)
	}
	return version
}

// Dirty tells every renderer, even one that looks after another took the mark, to prepare every
// instance again.
func TestADirtyMarkPreparesEveryInstanceAgainInEveryRenderer(test *testing.T) {
	instances := tenInstances()
	first, second := instances.TakeChanges(), instances.TakeChanges()
	instances.Dirty = true
	instances.MarkChanged(2)
	instances.TakeChanges()
	for index, seen := range []uint64{first, second} {
		if _, whole := instances.ChangedSince(seen); !whole {
			test.Errorf("renderer %d of 2 is not told to prepare every instance again", index+1)
		}
	}
}

// The record keeps no more changes than there are instances: a renderer that fell further behind
// prepares them all again, and one that kept up still finds only the new ones.
func TestTheRecordKeepsNoMoreChangesThanInstances(test *testing.T) {
	instances := tenInstances()
	behind := instances.TakeChanges()
	for range 4 {
		instances.MarkChanged(1, 2, 3)
		instances.TakeChanges()
	}
	keptUp := instances.TakeChanges()
	instances.MarkChanged(4)
	takeAndExpect(test, instances, keptUp, []int{4})
	if _, whole := instances.ChangedSince(behind); !whole {
		test.Error("a renderer that missed more changes than there are instances is not told to prepare them all")
	}
	if kept := len(instances.changes.indices); kept > len(instances.Transforms) {
		test.Errorf("the record keeps %d changes of %d instances", kept, len(instances.Transforms))
	}
}

// Clearing a mesh's Dirty mark counts it, so a renderer that did not see the mark still finds the
// mesh changed; a mesh not marked keeps its version.
func TestClearingAMeshsMarkCountsItsChange(test *testing.T) {
	mesh := &Mesh{}
	seen := mesh.Version()
	mesh.ClearDirty()
	if mesh.Version() != seen {
		test.Fatal("clearing a mesh not marked changed its version")
	}
	mesh.Dirty = true
	mesh.ClearDirty()
	if mesh.Dirty || mesh.Version() == seen {
		test.Errorf("after clearing: Dirty %v, version %d, want false and not %d", mesh.Dirty, mesh.Version(), seen)
	}
}

// Taking marks every frame allocates nothing once the record has grown to its size.
func TestTakingChangesEveryFrameAllocatesNothing(test *testing.T) {
	instances := tenInstances()
	seen := instances.TakeChanges()
	frame := func() {
		instances.MarkChanged(1, 2)
		version := instances.TakeChanges()
		instances.ChangedSince(seen)
		seen = version
	}
	frame()
	if allocations := testing.AllocsPerRun(100, frame); allocations != 0 {
		test.Errorf("a frame allocates %v times, want 0", allocations)
	}
}

// Version tells the version TakeChanges is about to reach, without taking the marks: after some
// instances changed, and after a Dirty mark.
func TestVersionForetellsTakeChangesWithoutTakingTheMarks(test *testing.T) {
	instances := tenInstances()
	instances.MarkChanged(1, 2)
	expectForetold(test, instances)
	instances.Dirty = true
	instances.MarkChanged(3)
	expectForetold(test, instances)
}

// expectForetold checks that Version leaves the marks and tells what TakeChanges then reaches.
func expectForetold(test *testing.T, instances *Instances) {
	test.Helper()
	foretold := instances.Version()
	if !instances.Dirty && len(instances.Changed) == 0 {
		test.Fatal("Version took the marks")
	}
	if taken := instances.TakeChanges(); taken != foretold {
		test.Errorf("Version foretold %d, TakeChanges reached %d", foretold, taken)
	}
}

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

// A program may build a set of instances again and write it over the old one (*forest =
// rebuilt), keeping the pointer its node holds. Its record starts again from nothing, so a
// renderer that saw a later version of the old one must prepare every instance again, not read
// past the new record's changes.
func TestInstancesWrittenOverInPlacePrepareEveryInstanceAgain(test *testing.T) {
	instances := tenInstances()
	instances.MarkChanged(1, 2, 3)
	seen := instances.TakeChanges()
	*instances = *tenInstances()
	instances.MarkChanged(4)
	instances.TakeChanges()
	if changed, whole := instances.ChangedSince(seen); !whole {
		test.Errorf("since a version of the instances written over: got %v, want every instance", changed)
	}
}
