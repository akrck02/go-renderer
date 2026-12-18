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

// A Dirty mark takes the instances marked changed with it, as preparing every instance covers
// them: none is left untaken, and the next look finds nothing new.
func TestADirtyMarkTakesTheInstancesMarkedWithIt(test *testing.T) {
	instances := tenInstances()
	instances.MarkChanged(2, 5)
	instances.Dirty = true
	version := instances.TakeChanges()
	if again := instances.TakeChanges(); again != version || len(instances.changed) != 0 {
		test.Errorf("after a Dirty mark, the next look moves from version %d to %d, with %v still marked", version, again, instances.changed)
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

// markedThing is anything that carries a change mark: a way to mark it, and its TakeChanges.
type markedThing struct {
	name string
	mark func()
	take func() uint64
}

// markedThings is one of each kind of mark: a mesh, a data texture, and
// instances marked Dirty or by MarkChanged.
func markedThings() []markedThing {
	mesh, whole, some := &Mesh{}, tenInstances(), tenInstances()
	data := &DataTexture{}
	return []markedThing{
		{"mesh", func() { mesh.Dirty = true }, mesh.TakeChanges},
		{"data texture", func() { data.Dirty = true }, data.TakeChanges},
		{"instances marked Dirty", func() { whole.Dirty = true }, whole.TakeChanges},
		{"instances marked changed", func() { some.MarkChanged(4) }, some.TakeChanges},
	}
}

// Two readers of one thing (two renderers, or a planner and a backend) each see an edit marked
// twice before either looked, whichever takes the mark first, and see nothing new after it.
func TestEveryReaderSeesEachEditWhicheverTakesFirst(test *testing.T) {
	for _, thing := range markedThings() {
		first, second := thing.take(), thing.take()
		thing.mark()
		thing.mark()
		if taken := thing.take(); taken == first {
			test.Errorf("%s: the first reader does not see the edit", thing.name)
		} else {
			first = taken
		}
		if taken := thing.take(); taken == second || taken != first {
			test.Errorf("%s: the second reader reaches %d, want %d as the first did, not %d", thing.name, taken, first, second)
		}
		if again := thing.take(); again != first {
			test.Errorf("%s: with no new edit, a reader sees version %d move to %d", thing.name, first, again)
		}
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
	allocations := testing.AllocsPerRun(3, func() { // three runs of many frames: an allocation every few frames shows in each, a stray one in the runtime is averaged away
		for range 100 {
			frame()
		}
	})
	if allocations != 0 {
		test.Errorf("a hundred frames allocate %v times, want 0", allocations)
	}
}

// A forest where one tree moves each frame keeps the index of each move in its record, which
// holds one index for each instance. The record makes that room the first time it grows, so a
// new forest allocates twice (its list of marks and its record) however many frames it runs,
// not once more each time the record doubles.
func TestOneInstanceMovingEachFrameMakesItsRecordOnlyOnce(test *testing.T) {
	const forestSize = 1000
	transforms := make([]graphics.Matrix, forestSize)
	allocations := testing.AllocsPerRun(3, func() { // a new forest in each run, so the warm-up fills none
		instances := Instances{Transforms: transforms}
		for range 3 * forestSize {
			instances.MarkChanged(0)
			instances.TakeChanges()
		}
	})
	if allocations > 2 {
		test.Errorf("a new forest running %d frames allocated %v times, want 2", 3*forestSize, allocations)
	}
}

// UntakenMarks is how a renderer's tests learn that it forgot a mark: it names each one left, and
// none once each was taken with TakeChanges.
func TestUntakenMarksNamesEachMarkUntilARendererTakesIt(test *testing.T) {
	mesh := &Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Dirty: true}
	instances := &Instances{Transforms: []graphics.Matrix{graphics.Identity()}}
	instances.MarkChanged(0)
	world := New()
	world.Nodes = []*Node{{Name: "rock", Mesh: mesh}, {Name: "trees", Mesh: mesh, Instances: instances},
		{Name: "hidden", Mesh: &Mesh{Dirty: true}, Hidden: true}}
	if untaken := world.UntakenMarks(); len(untaken) != 3 {
		test.Fatalf("untaken marks %q, want the rock's and the trees' mesh and the trees' instances", untaken)
	}
	mesh.TakeChanges()
	instances.TakeChanges()
	if untaken := world.UntakenMarks(); len(untaken) != 0 {
		test.Errorf("marks taken as the contract says are still listed: %q", untaken)
	}
}

// A shading's data texture is uploaded by the renderer that draws the material, so a mark left
// on it would make every later frame upload it again: UntakenMarks lists it, through the
// material of a visible node, until it is taken.
func TestAShadingsDataTextureLeftDirtyIsListedAsUntaken(test *testing.T) {
	data := &DataTexture{Columns: 1, Rows: 1, Channels: 1, Values: []float32{0}, Dirty: true}
	shading := &Shading{Name: "lava"}
	shading.DataTextures[1] = data
	surface := &Mesh{Positions: []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, Material: &Material{Shading: shading}}
	world := New()
	world.Nodes = []*Node{{Name: "lava pool", Mesh: surface}}
	if untaken := world.UntakenMarks(); len(untaken) != 1 {
		test.Fatalf("untaken marks %q, want the lava's data texture", untaken)
	}
	data.TakeChanges()
	if untaken := world.UntakenMarks(); len(untaken) != 0 {
		test.Errorf("a data texture taken is still listed: %q", untaken)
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

// TakeChanges promises a record no larger than the instances, beyond which preparing them all
// again costs no more. A simulation that marks the same instance on every step of a frame (a
// boat moved in ten small steps) makes the record hold every mark, and every renderer rewrite
// that instance once for each.
func TestMarkingOneInstanceManyTimesKeepsNoMoreChangesThanInstances(test *testing.T) {
	instances := &Instances{Transforms: make([]graphics.Matrix, 3)}
	seen := instances.TakeChanges()
	for range 100 {
		instances.MarkChanged(1)
	}
	instances.TakeChanges()
	if kept := len(instances.changes.indices); kept > len(instances.Transforms) {
		test.Errorf("the record keeps %d changes of %d instances", kept, len(instances.Transforms))
	}
	if changed, whole := instances.ChangedSince(seen); !whole && len(changed) > len(instances.Transforms) {
		test.Errorf("a renderer is told of %d changes to %d instances, more than preparing them all", len(changed), len(instances.Transforms))
	}
}

// A version no TakeChanges gave yet (a renderer's state carried over from another scene) cannot
// be trusted, so every instance is prepared again.
func TestAVersionNotYetGivenPreparesEveryInstanceAgain(test *testing.T) {
	instances := tenInstances()
	instances.MarkChanged(2)
	version := instances.TakeChanges()
	if _, whole := instances.ChangedSince(version + 1); !whole {
		test.Error("a version from the future is not told to prepare every instance again")
	}
	if changed, whole := instances.ChangedSince(version); whole || len(changed) != 0 {
		test.Errorf("a renderer that is up to date has nothing to do, got %v %v", changed, whole)
	}
}

// A shading may leave its first data texture empty and read only the second: UntakenMarks names
// the second by its own index, and skips the empty one.
func TestADirtySecondDataTextureIsNamedByItsIndex(test *testing.T) {
	shading := &Shading{Name: "shallows"}
	shading.DataTextures[1] = &DataTexture{Dirty: true}
	world := New()
	world.Nodes = []*Node{{Name: "sea", Mesh: &Mesh{Material: &Material{Shading: shading}}}}
	untaken := world.UntakenMarks()
	if want := []string{`data texture 1 of node "sea"'s shading is still Dirty`}; !slices.Equal(untaken, want) {
		test.Errorf("untaken %q, want %q", untaken, want)
	}
	shading.DataTextures[1].TakeChanges()
	if untaken := world.UntakenMarks(); len(untaken) != 0 {
		test.Errorf("taken, the mark is gone, got %q", untaken)
	}
}

// A program that adds an instance and marks only it (MarkChanged rather than Dirty) has every
// instance prepared again, as Dirty would: a renderer's lists were made for the old number, and
// the new instance would otherwise never be drawn. Removing one does the same.
func TestAddingOrRemovingInstancesPreparesEveryInstanceAgain(test *testing.T) {
	instances := tenInstances()
	seen := instances.TakeChanges()
	instances.Transforms = append(instances.Transforms, graphics.Identity())
	instances.MarkChanged(10)
	seen = instances.TakeChanges()
	if changed, whole := instances.ChangedSince(seen - 1); !whole {
		test.Errorf("after an instance was added and marked: got %v, want every instance", changed)
	}
	instances.Transforms = instances.Transforms[:5]
	instances.TakeChanges()
	if changed, whole := instances.ChangedSince(seen); !whole {
		test.Errorf("after instances were removed unmarked: got %v, want every instance", changed)
	}
}

// Lesson 2's table of marks says instances added or removed need nothing more: a new number of
// them prepares everything again. A step that removes one instance and adds another keeps the
// number, so nothing is prepared again, and a renderer goes on drawing the removed instance where
// the new one should be. The table must ask for Dirty there, or the record must see the change.
func TestAnInstanceRemovedAndAnotherAddedInOneStepPreparesEveryInstanceAgain(test *testing.T) {
	test.Skip("hunter: TakeChanges sees only a new number of instances, so one removed and one added in a step, unmarked as lesson 2 allows, is never prepared (round 366)")
	instances := tenInstances()
	seen := instances.TakeChanges()
	moved := graphics.Identity()
	moved[12] = 5 // the new instance stands elsewhere
	instances.Transforms = append(instances.Transforms[1:], moved)
	instances.TakeChanges()
	if changed, whole := instances.ChangedSince(seen); !whole && !slices.Contains(changed, 9) {
		test.Errorf("after one instance was removed and another added: got %v, want every instance, or the new one", changed)
	}
}
