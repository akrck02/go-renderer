package nintendo3ds

import "github.com/akrck02/go-renderer/draw2d"

// listSlots matches each list a frame paints to the slot whose corners it kept in the frames
// before, so a list drawn the same as then is drawn again from them, without laying it out. The
// order lists are painted in is no key: a frame that skips one (a menu closed, an eye not drawn)
// would move every later list into another's slot, and lay them all out again. A list is matched
// by what stays: itself, for a program that keeps its lists; else what it draws (its
// fingerprint), for one that makes them again each frame; else the slot at its place in the
// order; else any slot no list of this frame took. A new slot is made only when every slot is
// taken, so there are never more than the most lists one frame painted. Nothing is allocated
// once the slots are made.
type listSlots struct {
	slots []listSlot
	frame uint32 // the frame order counts in
	order int    // how many lists this frame has painted so far
}

// listSlot is what a slot was last taken for: the list, what it drew, and whether a list of this
// frame has taken it.
type listSlot struct {
	list        *draw2d.List
	fingerprint uint64
	taken       bool
}

// claim gives the slot for a list painted in a frame, with its fingerprint, and takes it. A new
// slot's index is the number of slots there were, so a caller keeping something for each slot
// adds one for it.
func (slots *listSlots) claim(list *draw2d.List, fingerprint uint64, frame uint32) int {
	if frame != slots.frame {
		slots.startFrame(frame)
	}
	place := slots.order
	slots.order++
	index := slots.matching(list, fingerprint, place)
	if index == len(slots.slots) {
		slots.slots = append(slots.slots, listSlot{})
	}
	slots.slots[index] = listSlot{list: list, fingerprint: fingerprint, taken: true}
	return index
}

// startFrame frees every slot for the frame's lists to take.
func (slots *listSlots) startFrame(frame uint32) {
	slots.frame, slots.order = frame, 0
	for index := range slots.slots {
		slots.slots[index].taken = false
	}
}

// matching is the free slot a list takes, in claim's order of preference, or len of the slots
// when every one is taken.
func (slots *listSlots) matching(list *draw2d.List, fingerprint uint64, place int) int {
	for index, slot := range slots.slots {
		if !slot.taken && slot.list == list {
			return index
		}
	}
	for index, slot := range slots.slots {
		if !slot.taken && slot.fingerprint == fingerprint {
			return index
		}
	}
	if place < len(slots.slots) && !slots.slots[place].taken {
		return place
	}
	for index, slot := range slots.slots {
		if !slot.taken {
			return index
		}
	}
	return len(slots.slots)
}

// release forgets every slot, with the lists they held.
func (slots *listSlots) release() { *slots = listSlots{} }
