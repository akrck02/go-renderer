package handles

import (
	"runtime"
	"testing"
	"weak"
)

type renderer struct{ name string }

// Two owners of one thing each find their own handle, not the other's.
func TestEachOwnerFindsItsOwnHandle(test *testing.T) {
	first, second := &renderer{"first"}, &renderer{"second"}
	var slot any
	In[renderer, int](&slot).Set(weak.Make(first), 1)
	In[renderer, int](&slot).Set(weak.Make(second), 2)
	list := In[renderer, int](&slot)
	for owner, want := range map[*renderer]int{first: 1, second: 2} {
		if got, found := list.Of(weak.Make(owner)); !found || got != want {
			test.Errorf("%s found %d (%v); want %d", owner.name, got, found, want)
		}
	}
	if _, found := list.Of(weak.Make(&renderer{"third"})); found {
		test.Error("an owner that set nothing found a handle")
	}
}

// Setting an owner's handle again replaces it: a thing that changed has one handle an owner.
func TestSettingAgainReplacesTheOwnersHandle(test *testing.T) {
	owner := weak.Make(&renderer{"only"})
	var list List[renderer, int]
	list.Set(owner, 1)
	list.Set(owner, 2)
	if got, _ := list.Of(owner); len(list) != 1 || got != 2 {
		test.Fatalf("%d entries, handle %d; want 1 entry, handle 2", len(list), got)
	}
}

// The handles of an owner that is gone are dropped when another owner sets its own: a lost
// context's buffers are not kept for ever, nor is its renderer.
func TestTheHandlesOfAGoneOwnerAreDropped(test *testing.T) {
	var list List[renderer, int]
	list.Set(weak.Make(&renderer{"gone"}), 1)
	runtime.GC()
	kept := &renderer{"kept"}
	list.Set(weak.Make(kept), 2)
	if len(list) != 1 || list[0].Handle != 2 {
		test.Fatalf("after the first owner went, the list holds %v", list)
	}
	runtime.KeepAlive(kept)
}

// Finding an owner's handle allocates nothing: it is asked for every draw.
func TestFindingAHandleAllocatesNothing(test *testing.T) {
	owner := &renderer{"drawing"}
	var list List[renderer, *renderer]
	list.Set(weak.Make(&renderer{"other"}), nil)
	list.Set(weak.Make(owner), owner)
	key := weak.Make(owner)
	allocations := testing.AllocsPerRun(100, func() {
		if handle, _ := list.Of(key); handle != owner {
			test.Fatal("the handle was not found")
		}
	})
	if allocations != 0 {
		test.Fatalf("finding a handle allocated %v times", allocations)
	}
}

// DropGone forgets a gone owner's handle without another owner setting its own, and allocates
// nothing doing it.
func TestDropGoneForgetsAGoneOwnersHandleWithoutAllocating(test *testing.T) {
	kept := &renderer{"kept"}
	var list List[renderer, int]
	list.Set(weak.Make(kept), 1)
	list.Set(weak.Make(&renderer{"gone"}), 2)
	runtime.GC()
	if allocations := testing.AllocsPerRun(1, list.DropGone); allocations != 0 {
		test.Errorf("dropping allocated %v times", allocations)
	}
	if len(list) != 1 || list[0].Handle != 1 {
		test.Fatalf("after the second owner went, the list holds %v", list)
	}
	runtime.KeepAlive(kept)
}
