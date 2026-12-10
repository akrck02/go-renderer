package handles

import (
	"runtime"
	"sync"
	"weak"
)

// Released collects the handles of things a program let go of, for their owner to delete in its
// graphics context. The collector frees a thing on a goroutine of its own, where no GL call may be
// made; the owner takes what was released on its own thread, once a frame.
type Released[Handle any] struct {
	mutex   sync.Mutex
	handles []Handle
}

// ReleaseWhenCollected adds a thing's handle to released once the thing is collected, if the
// owner of released still lives then: a gone owner's context took its objects with it.
func ReleaseWhenCollected[Thing, Handle any](thing *Thing, released weak.Pointer[Released[Handle]], handle Handle) {
	runtime.AddCleanup(thing, func(handle Handle) {
		if queue := released.Value(); queue != nil {
			queue.add(handle)
		}
	}, handle)
}

func (released *Released[Handle]) add(handle Handle) {
	released.mutex.Lock()
	defer released.mutex.Unlock()
	released.handles = append(released.handles, handle)
}

// Take moves what was released since the last Take into into, emptied first, and returns it: a
// frame that passes the same slice back allocates nothing once it is large enough.
func (released *Released[Handle]) Take(into []Handle) []Handle {
	released.mutex.Lock()
	defer released.mutex.Unlock()
	into = append(into[:0], released.handles...)
	clear(released.handles) // the taken handles may hold pointers: let them go
	released.handles = released.handles[:0]
	return into
}
