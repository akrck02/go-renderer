package handles

import (
	"runtime"
	"slices"
	"testing"
	"weak"

	"github.com/akrck02/go-renderer/internal/collectortest"
)

// An object made for a thing is deleted once the program lets go of the thing, and only once:
// DeleteAll after it leaves it alone, as the context may have given its name to another object.
func TestAnObjectIsDeletedOnceAfterItsThingIsLetGoOf(test *testing.T) {
	var deleted []int
	made := NewMade(func(handle int) { deleted = append(deleted, handle) })
	thing := new([16]byte)
	Keep(made, thing, 7)
	thing = nil
	for range 20 {
		runtime.GC()
		if made.DeleteReleased(); len(deleted) > 0 {
			break
		}
		runtime.Gosched()
	}
	made.DeleteAll()
	if !slices.Equal(deleted, []int{7}) {
		test.Fatalf("deleted %v, want [7] once", deleted)
	}
	_ = thing
}

// Release deletes every object, a placeholder added without a thing too; a thing collected after
// it does not delete its object a second time.
func TestDeleteAllDeletesEveryObjectAndLaterReleasesDeleteNothing(test *testing.T) {
	var deleted []int
	made := NewMade(func(handle int) { deleted = append(deleted, handle) })
	thing := new([16]byte)
	Keep(made, thing, 1)
	made.Add(2)
	made.DeleteAll()
	slices.Sort(deleted)
	if !slices.Equal(deleted, []int{1, 2}) {
		test.Fatalf("DeleteAll deleted %v, want [1 2]", deleted)
	}
	made.released.add(1) // as the collector would, once thing is freed
	made.DeleteReleased()
	if len(deleted) != 2 {
		test.Errorf("a thing collected after DeleteAll deleted %v again", deleted[2:])
	}
	runtime.KeepAlive(thing)
}

// A renderer calls DeleteReleased every frame: with nothing collected it allocates nothing.
func TestDeletingWhatWasReleasedAllocatesNothingOnAQuietFrame(test *testing.T) {
	made := NewMade(func(int) {})
	made.Add(1)
	if allocations := testing.AllocsPerRun(10, made.DeleteReleased); allocations != 0 {
		test.Errorf("a quiet frame's DeleteReleased allocated %v times", allocations)
	}
}

// A handle that is a pointer (a shading's program) is let go of once it is deleted: the slice
// DeleteReleased reuses from frame to frame must not keep it, or every program a game ever threw
// away would stay in memory.
func TestADeletedPointerHandleIsNotKeptByTheReusedSlice(test *testing.T) {
	made := NewMade(func(*[64]byte) {})
	thing, handle := new([16]byte), new([64]byte)
	Keep(made, thing, handle)
	handleGone := weak.Make(handle)
	thing, handle = nil, nil
	for range 20 {
		runtime.GC()
		if made.DeleteReleased(); len(made.made) == 0 {
			break
		}
		runtime.Gosched()
	}
	if len(made.made) != 0 {
		test.Fatal("the thing was never collected: this test has nothing to check")
	}
	runtime.GC()
	if handleGone.Value() != nil {
		test.Error("a deleted handle is still kept after DeleteReleased")
	}
	runtime.KeepAlive(made) // the renderer that owns it lives on
	_, _ = thing, handle
}

// A released owner the program still holds never takes from its queue again, so DeleteAll lets
// the queue go: the handles of things collected later must not pile up in it.
func TestDeleteAllLetsGoOfTheQueueSoLaterReleasesDoNotPileUp(test *testing.T) {
	made := NewMade(func(int) {})
	thing := new([16]byte)
	Keep(made, thing, 1)
	queue := weak.Make(made.released)
	made.DeleteAll()
	thing = nil
	if !collectortest.WaitFor(func() bool { return queue.Value() == nil }, func() {}) {
		test.Fatal("DeleteAll kept the queue that things collected later would fill")
	}
	if len(made.released.handles) != 0 {
		test.Errorf("a thing collected after DeleteAll queued %v", made.released.handles)
	}
	_ = thing
}

// An object deleted now (an owner that knows it will not draw it again) is deleted once, and is
// no longer among those kept: DeleteAll later leaves it alone.
func TestAnObjectDeletedNowIsDeletedOnceAndNoLongerKept(test *testing.T) {
	var deleted []int
	made := NewMade(func(handle int) { deleted = append(deleted, handle) })
	made.Add(1)
	made.Add(2)
	made.Delete(1)
	made.Delete(1)
	if kept := slices.Collect(made.All()); !slices.Equal(kept, []int{2}) {
		test.Errorf("kept %v after deleting 1, want [2]", kept)
	}
	made.DeleteAll()
	if !slices.Equal(deleted, []int{1, 2}) {
		test.Errorf("deleted %v, want [1 2], each once", deleted)
	}
}

// A thing written over in place (*mesh = rebuilt) keeps its address but not its GPU field, so its
// object is found by the address, to be filled again; once deleted, it is found no more, and a
// thing given another object finds that one.
func TestAnObjectIsFoundByItsThingsAddressUntilDeleted(test *testing.T) {
	made := NewMade(func(int) {})
	thing := new([16]byte)
	Keep(made, thing, 1)
	*thing = [16]byte{1} // written over in place
	if handle, found := Find(made, thing); !found || handle != 1 {
		test.Fatalf("found %v, %v; want the object kept for the thing", handle, found)
	}
	Keep(made, thing, 2) // a renderer that made it again, before the first was deleted
	made.Delete(1)
	if handle, found := Find(made, thing); !found || handle != 2 {
		test.Errorf("after deleting the old object, found %v, %v; want the new one", handle, found)
	}
	made.Delete(2)
	if _, found := Find(made, thing); found {
		test.Error("a deleted object is still found by its thing")
	}
	if _, found := Find(made, new([16]byte)); found {
		test.Error("a thing never kept found an object")
	}
	runtime.KeepAlive(thing)
}
