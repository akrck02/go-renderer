package nintendo3ds

import (
	"testing"

	"github.com/akrck02/go-renderer/draw2d"
)

// paintFrame claims a slot for each list in a frame, as FlatRenderer paints them, and gives the
// slots they got.
func paintFrame(slots *listSlots, frame uint32, lists ...*draw2d.List) []int {
	got := make([]int, len(lists))
	for index, list := range lists {
		got[index] = slots.claim(list, list.PlainFingerprint(), frame)
	}
	return got
}

// threeLists are three lists that draw different things.
func threeLists() (first, second, third *draw2d.List) {
	first, second, third = &draw2d.List{}, &draw2d.List{}, &draw2d.List{}
	first.Text("one", 10, 20, 12, draw2d.Regular, draw2d.MustHex("#ffffff"))
	second.Text("two", 10, 40, 12, draw2d.Regular, draw2d.MustHex("#ffffff"))
	third.Text("three", 10, 60, 12, draw2d.Regular, draw2d.MustHex("#ffffff"))
	return first, second, third
}

// A frame that skips a list (a menu closed for a frame) leaves the others in their own slots,
// so they are drawn again from their corners, not laid out again; and the skipped list finds its
// own slot when it comes back.
func TestAFrameThatSkipsAListLeavesTheOthersInTheirSlots(test *testing.T) {
	var slots listSlots
	first, second, third := threeLists()
	before := paintFrame(&slots, 1, first, second, third)
	skipping := paintFrame(&slots, 2, first, third)
	back := paintFrame(&slots, 3, first, second, third)
	if skipping[0] != before[0] || skipping[1] != before[2] {
		test.Errorf("skipping the second list moved the others from slots %v to %v", before, skipping)
	}
	if back[1] != before[1] || len(slots.slots) != 3 {
		test.Errorf("the second list came back to slot %d of %d, want its own %d of 3", back[1], len(slots.slots), before[1])
	}
}

// A program that makes its lists again each frame is matched by what they draw: the same drawing
// finds the slot it had, whichever list holds it.
func TestAListMadeAgainEachFrameFindsItsSlotByWhatItDraws(test *testing.T) {
	var slots listSlots
	first, second, third := threeLists()
	before := paintFrame(&slots, 1, first, second, third)
	_, second, third = threeLists()
	skipping := paintFrame(&slots, 2, second, third)
	if skipping[0] != before[1] || skipping[1] != before[2] {
		test.Errorf("the same drawings in new lists went from slots %v to %v", before[1:], skipping)
	}
}

// A list that changes, made again each frame, takes a free slot rather than another's or a new
// one: the slots never outnumber the lists of the busiest frame, and a frame of painting claims
// allocate nothing once the slots are made.
func TestChangingListsReuseTheSlotsWithoutAllocating(test *testing.T) {
	var slots listSlots
	first, second, _ := threeLists()
	paintFrame(&slots, 1, first, second)
	frame := uint32(1)
	allocations := testing.AllocsPerRun(10, func() {
		frame++
		changing := &draw2d.List{}
		slots.claim(changing, uint64(frame), frame)
		slots.claim(second, second.PlainFingerprint(), frame)
	})
	if allocations > 1 || len(slots.slots) != 2 { // 1: the new list itself, which the test makes
		test.Errorf("a frame of two lists allocated %v times and made %d slots, want no more than 2", allocations, len(slots.slots))
	}
}
