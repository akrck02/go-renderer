package handles

import (
	"os"
	"os/exec"
	"runtime"
	"testing"
	"weak"
)

type renderer struct{ name string }

// Two owners of one thing each find their own handle, not the other's.
func TestEachOwnerFindsItsOwnHandle(test *testing.T) {
	first, second := &renderer{"first"}, &renderer{"second"}
	var slot any
	In[renderer, int](&slot).Set(weak.Make(first), 1, 0)
	In[renderer, int](&slot).Set(weak.Make(second), 2, 0)
	list := In[renderer, int](&slot)
	for owner, want := range map[*renderer]int{first: 1, second: 2} {
		if got, _, found := list.Of(weak.Make(owner)); !found || got != want {
			test.Errorf("%s found %d (%v); want %d", owner.name, got, found, want)
		}
	}
	if _, _, found := list.Of(weak.Make(&renderer{"third"})); found {
		test.Error("an owner that set nothing found a handle")
	}
}

// Setting an owner's handle again replaces it: a thing that changed has one handle an owner.
func TestSettingAgainReplacesTheOwnersHandle(test *testing.T) {
	owner := weak.Make(&renderer{"only"})
	var list List[renderer, int]
	list.Set(owner, 1, 0)
	list.Set(owner, 2, 0)
	if got, _, _ := list.Of(owner); len(list) != 1 || got != 2 {
		test.Fatalf("%d entries, handle %d; want 1 entry, handle 2", len(list), got)
	}
}

// The handles of an owner that is gone are dropped when another owner sets its own: a lost
// context's buffers are not kept for ever, nor is its renderer.
func TestTheHandlesOfAGoneOwnerAreDropped(test *testing.T) {
	var list List[renderer, int]
	list.Set(weak.Make(&renderer{"gone"}), 1, 0)
	runtime.GC()
	kept := &renderer{"kept"}
	list.Set(weak.Make(kept), 2, 0)
	if len(list) != 1 || list[0].Handle != 2 {
		test.Fatalf("after the first owner went, the list holds %v", list)
	}
	runtime.KeepAlive(kept)
}

// Finding an owner's handle allocates nothing: it is asked for every draw.
func TestFindingAHandleAllocatesNothing(test *testing.T) {
	owner := &renderer{"drawing"}
	var list List[renderer, *renderer]
	list.Set(weak.Make(&renderer{"other"}), nil, 0)
	list.Set(weak.Make(owner), owner, 0)
	key := weak.Make(owner)
	allocations := testing.AllocsPerRun(100, func() {
		if handle, _, _ := list.Of(key); handle != owner {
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
	list.Set(weak.Make(kept), 1, 0)
	list.Set(weak.Make(&renderer{"gone"}), 2, 0)
	runtime.GC()
	if allocations := testing.AllocsPerRun(1, list.DropGone); allocations != 0 {
		test.Errorf("dropping allocated %v times", allocations)
	}
	if len(list) != 1 || list[0].Handle != 1 {
		test.Fatalf("after the second owner went, the list holds %v", list)
	}
	runtime.KeepAlive(kept)
}

// Each owner keeps the version of the thing its handle holds: a thing changed and uploaded by one
// owner is still at the old version for the other, which uploads it again.
func TestEachOwnerKeepsTheVersionItsHandleHolds(test *testing.T) {
	first, second := &renderer{"first"}, &renderer{"second"}
	var list List[renderer, int]
	list.Set(weak.Make(first), 1, 0)
	list.Set(weak.Make(second), 2, 0)
	list.Set(weak.Make(first), 1, 1) // the first uploaded the thing at its new version
	if _, version, _ := list.Of(weak.Make(second)); version != 0 {
		test.Errorf("the second owner's handle holds version %d; want 0, as it did not upload again", version)
	}
	if _, version, _ := list.Of(weak.Make(first)); version != 1 {
		test.Errorf("the first owner's handle holds version %d; want 1", version)
	}
}

// A program copies a thing already drawn (variant := *mesh, night := *day) and gives the copy a
// shape or picture of its own. The copy's GPU field carries the original's list, whose handles
// hold the original's; the copy is given a list of its own, and the original keeps its handle.
func TestACopiedThingIsGivenAListOfItsOwn(test *testing.T) {
	type thing struct{ GPU any }
	owner := new(int)
	original := &thing{}
	In[int, string](&original.GPU).Set(weak.Make(owner), "original's", 1)
	copied := *original
	if Kept[int, string](&copied.GPU) != nil {
		test.Error("the copy's slot gives the original's list as its own")
	}
	if _, _, found := In[int, string](&copied.GPU).Of(weak.Make(owner)); found {
		test.Error("the copy found the original's handle")
	}
	if handle, _, found := In[int, string](&original.GPU).Of(weak.Make(owner)); !found || handle != "original's" {
		test.Errorf("the original's handle is %q, %v after the copy was given its own", handle, found)
	}
	runtime.KeepAlive(owner)
}

// foreignListVariable asks the test to put a list In did not make in a slot, in a process of its
// own built with the runtime's pointer checks.
const foreignListVariable = "HANDLES_FOREIGN_LIST"

// A slot given a list In did not make (&List{}: a backend that prepares its handles itself, a
// test) must not make In read past that list's memory. In once took the slot's *List for the
// start of a larger record by an unsafe conversion, which the Go runtime's pointer checks stop:
// "checkptr: converted pointer straddles multiple allocations". The slot now holds In's own
// record, and a value of any other type is replaced, so the checks find nothing to stop. They are
// turned on with -d=checkptr, which every architecture has (-race, which also turns them on, is
// not on 386).
func TestInReadsOnlyMemoryItsSlotsListOwns(test *testing.T) {
	if os.Getenv(foreignListVariable) != "" {
		var slot any = &List[renderer, int]{}
		if list := In[renderer, int](&slot); list == nil {
			test.Fatal("no list")
		}
		return
	}
	if runtime.GOOS == "js" || runtime.GOOS == "wasip1" {
		test.Skip("no processes to start here")
	}
	command := exec.Command("go", "test", "-gcflags=all=-d=checkptr", "-count=1", "-run", "^"+test.Name()+"$", ".")
	command.Env = append(os.Environ(), foreignListVariable+"=1")
	if output, err := command.CombinedOutput(); err != nil {
		test.Errorf("In, given a list it did not make, under the runtime's pointer checks: %v\n%.400s", err, output)
	}
}
