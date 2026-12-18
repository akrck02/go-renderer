package handles

import (
	"runtime"
	"testing"
	"weak"
)

// A thing's handle is released once the program lets go of the thing and it is collected, for its
// owner to delete; one whose owner is gone first is not, as that owner's context took it along.
func TestAThingLetGoOfReleasesItsHandleWhileItsOwnerLives(test *testing.T) {
	released := &Released[int]{}
	thing := new([16]byte)
	ReleaseWhenCollected(thing, weak.Make(released), 7)
	thing = nil
	var taken []int
	for range 20 {
		runtime.GC()
		if taken = released.Take(taken); len(taken) > 0 {
			break
		}
		runtime.Gosched()
	}
	if len(taken) != 1 || taken[0] != 7 {
		test.Fatalf("released %v, want [7]", taken)
	}
	if taken = released.Take(taken); len(taken) != 0 {
		test.Fatalf("released %v again", taken)
	}
	_ = thing
}

// A renderer takes what was released once a frame, passing back the same slice: once it is large
// enough, a frame's Take allocates nothing, whatever was released.
func TestTakingWhatWasReleasedIntoTheSameSliceAllocatesNothing(test *testing.T) {
	var released Released[int]
	var into []int
	frame := func() {
		released.add(1)
		released.add(2)
		into = released.Take(into)
	}
	frame()
	allocations := testing.AllocsPerRun(3, func() { // three runs of many frames: an allocation every few frames shows in each, a stray one in the runtime is averaged away
		for range 100 {
			frame()
		}
	})
	if allocations != 0 {
		test.Errorf("a hundred frames' Take into the slice they passed back allocated %v times", allocations)
	}
	if len(into) != 2 {
		test.Errorf("took %v, want the two released", into)
	}
}
